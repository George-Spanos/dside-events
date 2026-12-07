# Automated publishing (venue watchers)

Watchers find events a curator would otherwise re-type; this is how what they
find reaches production with no person in the loop.

## What runs
Watchers write snapshot TSVs to `seed/drafts/auto/<source>.tsv` (standard seed
columns plus a `# auto-source: <id>` header) when they find newer events:
- `more-com`   — `seed/check-venues.py` (more.com: Theatre of NO, Half Note, Spiti)
- `snfcc`      — `seed/check-snfcc.js` (SNFCC / ΚΠΙΣΝ)
- `mood-spiti` — `seed/check-spiti.js` (Mood aggregator, Spiti Art Bar)
They keep their reports and exit codes unchanged — they never post.
## When
`seed/auto-publish.sh` is the fourth step of the `dside-venue-watch.service`
user timer, after the three watchers (weekly, staggered). It publishes every
draft in `seed/drafts/auto/`, then exits. Nothing else invokes it.
## The publish itself
Per draft it filters the snapshot to its fresh rows (see Dedup model), then calls
`seed/seed.sh "$link" <filtered-copy>` — the ordinary `/new` form,
one curator — so validation, slugs and the one-post-per-event rule apply
exactly as for a human. `seed.sh` prints `done: N created, M skipped, K
failed`; the script echoes one compact line per file. On success the draft is
**moved** into `seed/` as `auto-<source>-<YYYY-MM>.tsv` (publication month),
joining the committed baseline the watchers diff against. If that name already
exists the events are still posted, a `# republished <date>` line is appended
to the existing file, and the draft is discarded — keeping `seed/*.tsv` a
stable set. A draft whose run reports any failure is left for the next run;
other drafts still process, and the script exits nonzero if any failed.
## Dedup model
The server's duplicate rule is **per-poster**: `checkDuplicate` in
`event_form.go` calls `EventsByPosterBetween(posterID, …)`, so `/new` rejects an
event whose (curator, title, day) already exists with HTTP 422 — but only within
the *same* poster account. Because the automated curator posts under its own
identity, that rule alone would **not** reject events already live under the
human curator `george-spanos`, and the first run would duplicate every live
event. The per-poster 422 still catches same-curator re-posts, so re-running a
draft remains a no-op.

The real cross-curator guard is a **fresh-row filter** in
`seed/auto-publish.sh`: before publishing, each draft is filtered to the rows
whose normalized title is absent from the known-title baseline — the anchor text
of every `href="/e/…"` link on `https://events.dside.studio/upcoming` **plus**
the first column of every `seed/*.tsv`. Normalization is casefold + collapse
whitespace runs to a single space (same as the watchers' `norm()`; punctuation is
deliberately kept). Only the filtered rows are posted, via a temp copy — the
draft itself is never modified in place — and the per-file summary line reports
how many rows were filtered as already-known. Cross-source duplicates are
additionally prevented by **source ownership** (e.g. `more-com` excludes Spiti,
which `mood-spiti` owns).

Title-spelling variants across sources (e.g. Mood `Instinct feat. C. Baltazanis`
vs prod `Instinct feat. Costas Baltazanis`) pass the title filter and may
double-post **once**; from the second run the pipeline self-heals, because the
same `automated` curator re-posting the same title+day now hits its own
per-poster 422. Matching on venue+date instead was **rejected**: it would require
fetching every live event page, a cost disproportionate to this residual.
The automated curator posts under its own identity, so its events stay
distinguishable.
## Manual scans are unaffected
`make prod-seed` still loops `seed/*.tsv` (auto files are ordinary seed files;
their `#` lines are ignored), and a human in the browser meets the same
server-side dedup. Watcher reports and exit codes are untouched.
## Where the secret link lives
Never in the repo. Read from `$HOME/.config/dside-events/auto-publish-link`
(mode 0600); create it once with the curator's link (`make prod-curator` /
`make prod-curator-links`). If missing or empty the script prints one stderr
line and **exits 0** — the timer is not broken, nothing is published.
## Re-publish / disable
- **Re-publish**: `make prod-seed` posts the committed `seed/auto-*.tsv` as a
  human curator; or delete a target and let the next watcher run re-create and
  re-post it (existing events come back as skips).
- **Disable**: drop the fourth step below, or remove/chmod the link file — the
  script then no-ops.
## systemd wiring (applied on the server)
Append one chained step to the existing `dside-venue-watch.service`
`ExecStart`, after the three watchers and before the summary echo, keeping the
existing `test $s -le 3` exit logic intact:
    ExecStart=/bin/sh -c 's=0; <w1> || s=$(($s+1)); <w2> || s=$(($s+1)); <w3> || s=$(($s+1)); %h/dside-events/seed/auto-publish.sh || s=$(($s+1)); echo "…"; test $s -le 3'
Then `systemctl --user daemon-reload`. No notifications anywhere, by design.
