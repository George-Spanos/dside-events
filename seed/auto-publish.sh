#!/usr/bin/env bash
# auto-publish.sh — publish the snapshot drafts written by the venue watchers.
#
# The watchers (check-venues.py, check-snfcc.js, check-spiti.js) drop a
# snapshot TSV per source into seed/drafts/auto/ when they find something
# new. This script posts each draft as the automated curator through the
# ordinary /new form — same validation, slugs and one-post-per-event rule as
# a human — then moves the published draft into seed/ so it becomes part of
# the committed baseline the watchers diff against.
#
# The curator's secret link lives OUTSIDE the repo, in
#   $HOME/.config/dside-events/auto-publish-link   (mode 0600)
# so a leaked checkout cannot post. If it is missing this exits 0 with one
# note on stderr: the timer keeps running, nothing is published, setup is
# simply not done yet.
#
# Meant to be the last step of the dside-venue-watch systemd user service.
set -euo pipefail

REPO=$(cd "$(dirname "$0")/.." && pwd)

link_file=${XDG_CONFIG_HOME:-$HOME/.config}/dside-events/auto-publish-link
if [ ! -r "$link_file" ]; then
  echo "auto-publish: no secret link at $link_file — setup not done, skipping" >&2
  exit 0
fi
link=$(<"$link_file")
if [ -z "$link" ]; then
  echo "auto-publish: secret link file $link_file is empty — skipping" >&2
  exit 0
fi

shopt -s nullglob
drafts=("$REPO"/seed/drafts/auto/*.tsv)
shopt -u nullglob
if [ ${#drafts[@]} -eq 0 ]; then
  exit 0
fi

prod_url=${DSIDE_PROD_URL:-https://events.dside.studio}
ua="Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/128.0 Safari/537.36"

tmpdir=$(mktemp -d)
trap 'rm -rf "$tmpdir"' EXIT
known="$tmpdir/known.txt"

# Build the known (title, date) baseline ONCE: live events on production (the
# date is the -YYYY-MM-DD tail of each /e/ slug) plus (title, date) pairs from
# every committed seed/*.tsv (date is column 2). The server's duplicate rule is
# per-poster — posting under the `automated` curator does NOT reject events
# already live under the human curator — so this baseline is what stops the
# first run from re-posting everything already on the site. Keying on title
# AND date (not title alone) keeps recurring titles (same name, weekly slot)
# publishing for their new dates.
if ! curl -fsS --max-time 60 -A "$ua" -o "$tmpdir/prod.html" "$prod_url/upcoming"; then
  echo "auto-publish: cannot fetch $prod_url/upcoming — no known-title baseline, skipping publish" >&2
  exit 1
fi
python3 - "$REPO" "$tmpdir/prod.html" > "$known" <<'PY'
import html as html_mod
import pathlib, sys
repo = pathlib.Path(sys.argv[1])
html = pathlib.Path(sys.argv[2]).read_text(encoding="utf-8", errors="replace")
titles = set()
for href in html.split('href="/e/')[1:]:
    t = href.split(">", 1)[1].split("<", 1)[0].strip()
    if t:
        titles.add(t)

def norm(s):
    return " ".join(s.casefold().split())

# (norm_title, date) pairs from prod: date from the slug tail -YYYY-MM-DD.
# The segment after href="/e/ runs to the closing quote (then the anchor
# text), so cut the slug on '"' — and unescape the anchor text, which
# arrives HTML-escaped (&amp; for &, &#34; for quotes in event titles).
known = set()
for href in html.split('href="/e/')[1:]:
    slug = href.split('"', 1)[0].rstrip("/")
    t = html_mod.unescape(href.split(">", 1)[1].split("<", 1)[0].strip())
    if not t:
        continue
    parts = slug.rsplit("-", 3)
    if len(parts) == 4 and all(p.isdigit() for p in parts[1:]):
        known.add((norm(t), f"{parts[1]}-{parts[2]}-{parts[3]}"))
    else:
        known.add((norm(t), "*"))  # undated: block this title on every date
for tsv in sorted((repo / "seed").glob("*.tsv")):
    for line in tsv.read_text(encoding="utf-8", errors="replace").splitlines():
        if line and not line.startswith("#") and not line.startswith("title\t"):
            col = line.split("\t")
            known.add((norm(col[0].strip()), col[1].strip() if len(col) > 1 else "*"))
print("\n".join(f"{t}\t{d}" for t, d in sorted(known)))
PY

failed=0
for f in "${drafts[@]}"; do
  name=$(basename "$f")

  # Filter the draft down to rows whose normalized title is not already known.
  # Deliberately conservative (casefold + collapse whitespace, punctuation
  # kept): spelling variants across sources pass here and may double-post once;
  # from the second run the same `automated` curator re-posting the same
  # title+day hits the server-side per-poster 422 and self-heals.
  fresh="$tmpdir/fresh.tsv"
  filtered=$(python3 - "$known" "$f" "$fresh" <<'PY'
import pathlib, sys
known = set()
for line in pathlib.Path(sys.argv[1]).read_text(encoding="utf-8").splitlines():
    t, _, d = line.rpartition("\t")
    known.add((t, d))
src = pathlib.Path(sys.argv[2])
out = pathlib.Path(sys.argv[3])

def norm(s):
    return " ".join(s.casefold().split())

kept, filtered = [], 0
for line in src.read_text(encoding="utf-8", errors="replace").splitlines():
    if not line or line.startswith("#"):
        kept.append(line)
        continue
    col = line.split("\t")
    key = (norm(col[0].strip()), col[1].strip() if len(col) > 1 else "*")
    if key in known or (key[0], "*") in known:
        filtered += 1
        continue
    kept.append(line)
out.write_text("\n".join(kept) + "\n", encoding="utf-8")
print(filtered)
PY
  )

  # The source id names the committed baseline file; the watcher writes a
  # `# auto-source: <id>` header, otherwise fall back to the file stem.
  source=$(grep -m1 -E '^# *auto-source:' "$f" 2>/dev/null \
             | sed -E 's/^# *auto-source:[[:space:]]*//; s/[[:space:]]+$//') || true
  [ -n "$source" ] || source=${name%.tsv}

  # Publish the FILTERED copy (the draft itself is never modified in place);
  # on success the original full snapshot still becomes the baseline.
  if out=$("$REPO"/seed/seed.sh "$link" "$fresh" 2>&1); then
    counts=$(printf '%s\n' "$out" | sed -n 's/^done: //p' | tail -1)
    target="$REPO/seed/auto-${source}-$(date +%Y-%m).tsv"
    if [ -e "$target" ]; then
      # A snapshot for this source already landed this month: the events were
      # still posted (duplicates came back as skips), so record the re-run in
      # the baseline and drop the draft, keeping seed/*.tsv a stable set.
      printf '# republished %s\n' "$(date +%F)" >> "$target"
      rm -f "$f"
      echo "auto-publish: $name -> $target (already present, republished) ${counts:-published}, $filtered filtered as already-known"
    else
      mv "$f" "$target"
      echo "auto-publish: $name -> $target ${counts:-published}, $filtered filtered as already-known"
    fi
  else
    failed=$((failed+1))
    echo "auto-publish: $name FAILED" >&2
    printf '%s\n' "$out" >&2
  fi
done

[ "$failed" = 0 ]
