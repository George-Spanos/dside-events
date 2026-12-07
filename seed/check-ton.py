#!/usr/bin/env python3
"""check-ton.py — watch theatreoftheno.com for new music and jazz nights.

Theatre of the NO publishes its programme only on its own WordPress site; it
does not list on more.com (the venue filter in check-venues.py returns 0 for
it), so this watcher reads the venue's own "what's on" page. The homepage
carries one card per current event and a generated CSS rule per event slug
with the dates and time, e.g.

    a[href*="jazz-ensembles-university-of-athens"].entry-featured-image-url::before {
        content: "Thursday, December 10, at 21:00";
    }

Dates are prose (English or Greek), not markup, so the label is parsed
here: explicit days ("December 10", "18 and 19 December", "25 και 26
Δεκεμβρίου, 1 και 2 Ιανουαρίου") become one row per date. A label that is
only a recurrence ("every Sunday at 20:30") is reported but not drafted:
guessing dates for the automated publisher is worse than asking for
curation.

Each event page also gives the price and the Ticketmaster link. Like the
other watchers, this compares titles and source URLs with production plus
every committed seed/*.tsv, writes a draft for the automated curator into
seed/drafts/auto/, and exits 1 when something new turned up.

Runs from the dside-venue-watch systemd user timer, after check-venues.py.
"""

import datetime as dt
import html
import pathlib
import re
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

REPO = pathlib.Path(__file__).resolve().parent.parent
REPORT = REPO / "seed" / "theatre-of-no-watch-report.txt"
# Machine-readable snapshot the auto-publisher pushes to production.
DRAFT = REPO / "seed" / "drafts" / "auto" / "theatreofno.tsv"
PROD_URL = "https://events.dside.studio"
SITE = "https://theatreoftheno.com"
VENUE = "Theatre of the NO, Metaxourgeio"

TSV_HEADER = ["title", "date", "time", "venue", "price", "tags", "description",
              "label1", "url1", "label2", "url2", "label3", "url3",
              "until", "weekdays"]

UA = ("Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 "
      "(KHTML, like Gecko) Chrome/128.0 Safari/537.36")

# Only the music programme: the plays have their own listing elsewhere and
# are curated by hand.
MUSIC_CATEGORIES = ("category-no-music", "category-jazz")

MONTHS = {
    "january": 1, "february": 2, "march": 3, "april": 4, "may": 5, "june": 6,
    "july": 7, "august": 8, "september": 9, "october": 10, "november": 11,
    "december": 12,
    "ιανουαρίου": 1, "φεβρουαρίου": 2, "μαρτίου": 3, "απριλίου": 4,
    "μαΐου": 5, "ιουνίου": 6, "ιουλίου": 7, "αυγούστου": 8,
    "σεπτεμβρίου": 9, "οκτωβρίου": 10, "νοεμβρίου": 11, "δεκεμβρίου": 12,
}
MONTH_RE = re.compile(
    r"(?<![\w])(%s)(?![\w])" % "|".join(sorted(MONTHS, key=len, reverse=True)),
    re.IGNORECASE)


def fetch(url, tries=4):
    """GET with a browser UA; back off on rate limiting and server errors."""
    req = urllib.request.Request(url, headers={"User-Agent": UA, "Accept-Language": "en,el"})
    for attempt in range(tries):
        try:
            with urllib.request.urlopen(req, timeout=45) as r:
                return r.read().decode("utf-8", "replace")
        except urllib.error.HTTPError as e:
            if e.code not in (429, 500, 502, 503, 504) or attempt == tries - 1:
                raise
            time.sleep(5 * (attempt + 1))
        except urllib.error.URLError:
            if attempt == tries - 1:
                raise
            time.sleep(3)
    return ""


def cell(v):
    """One TSV cell: tabs/newlines in a field would corrupt the row."""
    return " ".join(str(v or "").split())


def clip(s, limit=700):
    """Truncate a description on a word boundary (never mid-word)."""
    s = cell(s)
    if len(s) <= limit:
        return s
    cut = s[:limit].rstrip()
    sp = cut.rfind(" ")
    return cut[:sp].rstrip() if sp > 0 else cut


def css_unescape(s):
    return (s.replace("\\A", " ").replace('\\"', '"').replace("\\'", "'")
             .replace("\\2019", "'").replace("\\2013", "-"))


def homepage_cards(page):
    """[(title, event_url, label)] for every music/jazz card on the homepage."""
    dates = {}
    for m in re.finditer(
            r'a\[href\*="([^"]+)"\]\.entry-featured-image-url::before\s*'
            r'\{\s*content:\s*"((?:[^"\\]|\\.)*)";', page, re.S):
        key = urllib.parse.unquote(html.unescape(m.group(1))).rstrip("/")
        dates[key] = css_unescape(m.group(2))

    cards = []
    for m in re.finditer(r'(?s)<article id="post-\d+" class="([^"]*)".*?</article>', page):
        classes, block = m.group(1), m.group(0)
        if not any(c in classes.split() for c in MUSIC_CATEGORIES):
            continue
        link = re.search(r'href="(https://theatreoftheno\.com/[^"]+)"', block)
        title = re.search(r'(?s)<h2 class="entry-title">\s*<a[^>]*>(.*?)</a>', block)
        if not link or not title:
            continue
        url = link.group(1)
        key = urllib.parse.unquote(url).rstrip("/")
        label = next((v for k, v in dates.items()
                      if key.endswith(k) or k.endswith(key)), "")
        cards.append((" ".join(html.unescape(re.sub(r"<[^>]+>", "", title.group(1))).split()),
                      url, label))
    return cards


def month_days(rest):
    """[(month, day)] from a prose date label, in reading order."""
    out = []
    matches = list(MONTH_RE.finditer(rest))
    for i, m in enumerate(matches):
        month = MONTHS[m.group(1).casefold()]
        before = rest[matches[i - 1].end():m.start()] if i else rest[:m.start()]
        days = [int(n) for n in re.findall(r"(?<!\d)(\d{1,2})(?!\d)", before)
                if 1 <= int(n) <= 31]
        if not days:
            # Month-first labels ("December 10", "December 23 at 20:30").
            after = rest[m.end():matches[i + 1].start() if i + 1 < len(matches) else len(rest)]
            days = [int(n) for n in re.findall(r"(?<!\d)(\d{1,2})(?!\d)", after)
                    if 1 <= int(n) <= 31][:1]
        out.extend((month, d) for d in days)
    return out


def parse_label(label, today):
    """[(date, time)] for the explicit dates in a homepage label; [] if prose only."""
    text = " ".join(html.unescape(label).split())
    times = re.findall(r"(?<!\d)(\d{1,2})[:.](\d{2})(?!\d)", text)
    clock = f"{int(times[0][0]):02d}:{times[0][1]}" if times else ""
    rest = re.sub(r"(?<!\d)\d{1,2}[:.]\d{2}(?!\d)", " ", text)
    out = []
    for month, day in month_days(rest):
        try:
            d = dt.date(today.year, month, day)
        except ValueError:
            continue
        if d < today - dt.timedelta(days=1):
            try:
                d = dt.date(today.year + 1, month, day)
            except ValueError:
                continue
        if d >= today - dt.timedelta(days=1):
            out.append((d, clock))
    return out


def page_text(page):
    page = re.sub(r"(?is)<title>.*?</title>", " ", page)
    page = re.sub(r"(?is)<(script|style|noscript).*?</\1>", " ", page)
    page = re.sub(r"(?i)<br\s*/?>", "\n", page)
    page = re.sub(r"(?i)</(p|div|h\d|li|tr)>", "\n", page)
    page = re.sub(r"<[^>]+>", " ", page)
    page = html.unescape(page)
    page = re.sub(r"[ \t\xa0]+", " ", page)
    return [line.strip() for line in page.splitlines() if line.strip()]


NOISE = ("cookie", "consent", "technical storage", "website & social", "home »",
         "subscribe", "follow", "previous events", "contact us", "address",
         "manage", "functional", "preferences", "statistics", "marketing",
         "% style", "web development", "powered by")


def english_blurb(lines):
    """First one or two English body paragraphs; the Greek blurb if none."""
    picked = []
    for line in lines:
        low = line.casefold()
        if any(n in low for n in NOISE):
            continue
        if len(line) < 70 or line.startswith(("Date", "Ticket", "PR ", "THEATRE")):
            continue
        latin = len(re.findall(r"[A-Za-z]", line))
        greek = len(re.findall(r"[\u0370-\u03ff]", line))
        if latin > 2 * greek and latin > 40:
            picked.append(line)
            if len(" ".join(picked)) > 300 or len(picked) == 2:
                return clip(" ".join(picked))
    if picked:
        return clip(" ".join(picked))
    for line in lines:
        low = line.casefold()
        greek = len(re.findall(r"[\u0370-\u03ff]", line))
        if (greek > 40 and len(line) >= 70
                and not any(n in low for n in NOISE)):
            return clip(line)
    return ""


def page_details(url):
    """(price, ticket_url, description) from one event page."""
    page = fetch(url)
    price = ""
    m = re.search(r"Ticket Price:\s*€\s*([\d.,]+)", page)
    if m:
        price = f"{m.group(1)}€"
    tickets = re.findall(r"https://www\.ticketmaster\.gr/[^\"'\s<>]*_sen_\d+\.html", page)
    return price, (tickets[0] if tickets else ""), english_blurb(page_text(page))


def seed_dates(col):
    """Every date a seed row stands for, expanding until/weekdays repeats."""
    out = []
    try:
        start = dt.date.fromisoformat(col[1])
    except (IndexError, ValueError):
        return out
    try:
        end = dt.date.fromisoformat(col[13]) if len(col) > 13 and col[13] else start
    except ValueError:
        end = start
    if len(col) > 14 and col[14]:
        names = ["mon", "tue", "wed", "thu", "fri", "sat", "sun"]
        wanted = {names.index(d.strip().lower()) for d in col[14].split(",")
                  if d.strip().lower() in names}
        d = start
        while d <= end:
            if d.weekday() in wanted:
                out.append(d.isoformat())
            d += dt.timedelta(days=1)
    else:
        out.append(start.isoformat())
    return out


def known_baseline():
    """Production/seed titles, (title, date) pairs, and seed source URLs."""
    titles, pairs, urls, url_dates = set(), set(), set(), {}
    page = fetch(f"{PROD_URL}/upcoming")
    for href in page.split('href="/e/')[1:]:
        slug = href.split('"', 1)[0].rstrip("/")
        t = html.unescape(href.split(">", 1)[1].split("<", 1)[0].strip())
        if not t:
            continue
        titles.add(norm(t))
        parts = slug.rsplit("-", 3)
        if len(parts) == 4 and all(p.isdigit() for p in parts[1:]):
            pairs.add((norm(t), f"{parts[1]}-{parts[2]}-{parts[3]}"))
    for tsv in sorted((REPO / "seed").glob("*.tsv")):
        for line in tsv.read_text(errors="replace").splitlines():
            if not line or line.startswith("#") or line.startswith("title\t"):
                continue
            col = line.split("\t")
            titles.add(norm(col[0]))
            for d in seed_dates(col):
                pairs.add((norm(col[0]), d))
            for idx in (8, 10, 12):
                if len(col) > idx and col[idx].strip().startswith("http"):
                    u = urllib.parse.unquote(col[idx].strip()).rstrip("/").casefold()
                    urls.add(u)
                    url_dates.setdefault(u, set()).update(seed_dates(col))
    return titles, pairs, urls, url_dates


def norm(s):
    return " ".join(s.casefold().split())


def canon(url):
    return urllib.parse.unquote(url.strip()).rstrip("/").casefold()


def write_draft(rows):
    DRAFT.parent.mkdir(parents=True, exist_ok=True)
    out = ["# auto-source: theatreofno",
           f"# generated: {dt.datetime.now(dt.UTC):%Y-%m-%dT%H:%M:%SZ}",
           "# " + "\t".join(TSV_HEADER)]
    out.extend("\t".join(r) for r in rows)
    DRAFT.write_text("\n".join(out) + "\n")


def main():
    today = dt.date.today()
    known_titles, known_pairs, known_urls, known_url_dates = known_baseline()
    page = fetch(f"{SITE}/")
    cards = homepage_cards(page)
    lines = [f"theatre of the NO watch {dt.datetime.now(dt.UTC):%Y-%m-%d %H:%M} UTC",
             f"{len(known_titles)} titles and {len(known_urls)} source URLs known (prod + seed/*.tsv)",
             f"{len(cards)} music/jazz card(s) on {SITE}/"]
    new, draft_rows, unparsed, failed = 0, [], [], 0
    for title, url, label in cards:
        key = canon(url)
        shown = next((u for u in known_urls if key == u or key in u or u in key), None)
        url_known = shown is not None
        covered = known_url_dates.get(shown, set()) if shown else set()
        dates = parse_label(label, today)
        if not dates:
            unparsed.append(title)
            if not (norm(title) in known_titles or url_known):
                new += 1
                lines.append(f"\n  NEW (date not parsed) — {title}")
                lines.append(f"       {label or 'no dated label'}  |  {url}")
            continue
        fresh = [(d, t) for d, t in dates
                 if d >= today
                 and (norm(title), d.isoformat()) not in known_pairs
                 and d.isoformat() not in covered]
        if not fresh:
            continue
        new += 1
        try:
            price, ticket, desc = page_details(url)
        except Exception as e:  # report, don't die: the other cards still draft
            failed += 1
            lines.append(f"\n  FETCH FAILED — {title}: {e}")
            lines.append(f"       {url}")
            continue
        time.sleep(1)
        when = ", ".join(f"{d.isoformat()} {t}".strip() for d, t in fresh)
        lines.append(f"\n  NEW {when} — {title}")
        lines.append(f"       {url}")
        for d, t in fresh:
            row = [cell(title), d.isoformat(), t, VENUE, price, "concert", desc,
                   "Event page (Theatre of the NO)", url]
            if ticket:
                row += ["Tickets (Ticketmaster)", ticket]
            else:
                row += ["", ""]
            row += ["", "", "", ""]
            draft_rows.append(row)
    if unparsed:
        lines.append("\nunparsed labels (reported, not drafted): " + ", ".join(unparsed))
    if failed:
        lines.append(f"\n{failed} card(s) could not be read; next run retries them")
    lines.append(f"\ntotal new: {new}")
    try:
        if draft_rows:
            write_draft(draft_rows)
        elif DRAFT.exists():
            DRAFT.unlink()
    except Exception as e:
        lines.append(f"\nDRAFT WRITE FAILED: {e}")
        REPORT.write_text("\n".join(lines) + "\n")
        print("\n".join(lines))
        sys.exit(2)
    REPORT.write_text("\n".join(lines) + "\n")
    print("\n".join(lines))
    sys.exit(2 if failed else 1 if new else 0)


if __name__ == "__main__":
    main()
