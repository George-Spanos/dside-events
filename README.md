# dside events

Event discovery for Athens. One Go binary, one SQLite file, server-rendered
HTML. Product spec: `PROJECT.md`.

## Run locally

Everything goes through `make` (`make help` lists the targets):

    make run                                  # dev server on 127.0.0.1:8080
    make curator NAME="Maria P." [SLUG=maria] # a curator; prints their secret link
    make curator-links                        # every curator's secret link
    make check                                # fmt + vet + unit tests + e2e

Without make:

    ADDR=127.0.0.1:8080 go run . serve

Prints exactly one line to stdout (`listening on http://127.0.0.1:8080`) and
logs to stderr.

## Pages

| Path | What it shows |
|---|---|
| `/`, `/?tag=x` | home: the events of the next five Athens days as one chronological stream of date cards (a fixed founder decision, not a setting); "All upcoming events →" leads to the full list |
| `/upcoming`, `/upcoming?tag=x` | all upcoming events, day-grouped |
| `/mine` | My feed: your Upcoming, Past and Hidden events |
| `/e/{slug}` | one event; Follow / Hide, and how many follow it |
| `/e/{slug}/calendar.ics` | the same event as a calendar file (RFC 5545), for Google Calendar and the rest; the page links it as "Add to calendar", beside a Share button that copies the URL |
| `/p/{slug}` | a curator's events |
| `/account` | your secret link, forget / delete |
| `/robots.txt` | crawl rules; everything but `/k/` is open, and it names the sitemap |
| `/sitemap.xml` | the canonical URLs: both lists, one page per tag, per curator and per event |

The home stream always renders; with nothing in the five-day window it shows
one card for today carrying the empty-state copy, which is also where a
visitor without a session is told what Follow costs.

Every upcoming row, on every page, carries the Follow toggle
(`POST /e/{slug}/follow` with `state=follow|hide|clear`); a pressed one reads
`✓ Following`. Hiding is offered on every row and on the event page, and stays
private. Unknown `tag` values are 404. An event carries at most 3 links.

## Search

Every page names the URL that should rank for it (`seo.go`). The same events
appear on several paths, so: `/upcoming?tag=x` is the landing page for its tag
and home with a tag points at it; one date of a repeating event stands for the
run and its other dates point at that one, which is also the only date in the
sitemap and the only one carrying the schema.org `Event`. Private pages, forms
and errors carry `noindex`. Structured data only repeats what the page shows —
no organizer (a curator posts a listing, they do not put the event on) and no
price unless the free-text price holds one unambiguous number.

| Route | Form fields |
|---|---|
| `POST /e/{slug}/follow` | `state` = `follow`, `hide` or `clear`; `back` |

## Accounts

There is no sign-up and no email. Everyone browses; the first press of
Follow of an event creates an anonymous account and keeps it in a cookie
(`session`, HttpOnly, SameSite=Lax, 365 days). The account page shows a
**secret link** (`/k/<key>`): opening it on another device continues the same
account there, and opening it while another account's cookie is present
switches to the link's account. "Get a new link" replaces the key (the old
link stops working; devices already using the account stay in). "Forget this
device" drops the cookie only; the link still opens the account. "Delete
account" removes the account, its follows, hidden events and sessions.

Curators (posters) are created by hand and log in with the same kind of link:

    go run . add-poster -name "Maria P." [-slug maria]

prints two lines, `poster <slug>` and `link <BASE_URL>/k/<key>`. Send the link
to the curator; opening it logs them in and lands on `/mine`. Re-running for a
slug that already exists changes nothing and prints `poster <slug>` followed by
`link (unchanged, run poster-link to get a new one)`. To replace a curator's
link (lost, leaked, or never received):

    go run . poster-link -slug maria

prints `link <BASE_URL>/k/<key>`; an unknown slug exits 1. Both commands work
while the server runs (SQLite WAL) and need the same `DB_PATH` and `BASE_URL`.

Keys are 32 random bytes (base64url, 43 characters) stored as-is in the
database, which is the trust boundary; sessions are stored hashed as before.

## Configuration (environment)

| Variable | Default | Meaning |
|---|---|---|
| `ADDR` | `:8080` | listen address (`127.0.0.1:0` picks a free port) |
| `DB_PATH` | `events.db` | SQLite file (WAL mode) |
| `BASE_URL` | `http://localhost:8080` | public URL; secret links are built from it. `serve` without it uses the address it actually listens on (so `ADDR=127.0.0.1:0` still prints working links); the CLI uses the default |
| `SECURE_COOKIES` | `false` | set `true` behind HTTPS |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |

## Docker

Local build:

    docker compose up --build
    docker compose exec events /dside-events add-poster -name "You"

Production (Watchtower-friendly): every push to `main` runs `make check` and
publishes `ghcr.io/george-spanos/dside-events:latest` (plus a `:<sha>` tag) via
`.github/workflows/build.yml` (no secrets needed: it logs in to GHCR with the workflow's own `GITHUB_TOKEN`). On the server:

    BASE_URL=https://events.example.com make prod-up
    make prod-curator NAME="Maria P."         # one curator, appended to curators.txt
    make prod-curator-links                   # every curator's link (rewrites curators.txt)

`prod-curator` writes the curator to the production database and appends the
`poster <slug>` / `link <url>` pair it prints to `curators.txt` (gitignored), so
the roster and its links live in that one private file rather than in the
Makefile. It is idempotent: a curator who already exists prints
`link (unchanged, …)`, and because that is not a usable link, `curators.txt` is
left alone — recover the existing one with `prod-curator-links`, or replace it
with `poster-link -slug <slug>`. Note the asymmetry: `prod-curator` **appends**,
`prod-curator-links` **overwrites**.

`NAME` and `SLUG` are deliberately not `?=`, so an exported `NAME` in your shell
cannot end up naming a curator in production. Pass them on the command line.

The service has `restart: always`, so
Watchtower pulls the new image and restarts the container on its own.

## Finding events

The seed files are written from real listings, and the finding is automated
up to the point where taste is needed:

    make fetch CATEGORY=theater FROM=2026-09-10 TO=2026-10-31   # -> seed/drafts/theater-....tsv
    make seed-check FILE=seed/theater-athens-2026-10.tsv        # rules, links, duplicates on prod
    make seed FILE=seed/theater-athens-2026-10.tsv              # publish on the local server
    make prod-seed FILE=seed/theater-athens-2026-10.tsv         # publish on production

`seed/fetch.py` (standard-library Python) reads more.com, which marks every
concert, play and screening up with schema.org data, keeps the Attica ones in
the window, opens each event page for its dates, venues and prices, and
writes a draft in the seed TSV format: Greek blurb, promoter's title, one row
per venue and time slot, weekly runs collapsed to `until`/`weekdays`. A `#`
line above each event carries popularity, date count and sold-out count for
curation; `--json` dumps everything. The draft is not for publishing: someone
picks what belongs, rewrites the description in the house style and adds a
second link. The Claude Code skill `.claude/skills/find-events/SKILL.md`
does that whole loop (fetch, curate, research, write, check) and stops before
`make prod-seed` unless told to publish. `seed/check.py` applies the form's
rules to a file, GETs every link and warns about titles already on
production, so a bad row fails before publishing rather than half-way through.

### Venue watch

The venues we follow closely are checked daily by a systemd user timer on
minisrv: Half Note and Spiti Art Bar on more.com (`seed/check-venues.py`),
the Stavros Niarchos Foundation Cultural Center on its own WordPress API
(`seed/check-snfcc.js`, which needs a real browser because Akamai blocks
plain HTTP clients), and Theatre of the NO on its own homepage
(`seed/check-ton.py`); that venue does not list on more.com, so the venue
filter there returns nothing for it.

    seed/check-venues.py                      # or: systemctl --user start dside-venue-watch.service
    cat seed/venue-watch-report.txt           # the last more.com report
    cat seed/snfcc-watch-report.txt           # the last SNFCC report
    cat seed/theatre-of-no-watch-report.txt   # the last Theatre of the NO report

Each script compares event titles against what is live on production plus
every committed `seed/*.tsv` and exits 1 when something new turned up; the
reports land in `seed/*-watch-report.txt`. Feed a report to the find-events
skill to do the rest. `check-snfcc.js` needs `seed/node_modules`
(`bun add puppeteer-core @puppeteer/browsers`) and the Chrome for Testing
binary under `~/.omp/puppeteer`. Edit `VENUES` in `check-venues.py` to follow more
more.com venues. The units live in
`~/.config/systemd/user/dside-venue-watch.{service,timer}` (daily at 09:00
Athens time, up to 15 minutes of random delay); linger is on for gspanos,
so the timer runs without a login.

Republishing the seed files after correcting them:

    make prod-reset-events                    # backs up first, then empties the events
    make prod-seed                            # publishes every seed/*.tsv

`prod-seed` takes all of `seed/*.tsv` in one go, as one curator (`CURATOR`,
default `george-spanos`), and is safe to re-run: an event that already exists
(same curator, title and day) comes back 422 and is reported as skipped, so
nothing is created twice and nothing already posted is modified. Add
`FILE=seed/<events>.tsv` to publish a single file. It exits non-zero if any
file had a failure, after trying them all.

`reset-events` deletes every event and every follow of one, and clears
`retired_slugs` with them. Clearing the retirements is the point: an ordinary
delete retires each slug so it can never be reused, and reseeding the same
events would land on `<slug>-2` and change every public URL. Accounts are not
touched, so curators keep their secret links and attendees keep their devices —
but their follows go with the events, and they are not told.

The command refuses without `-yes`, printing how many events it would remove.
Editing one event in place (`/e/{slug}/edit`) keeps its slug and its follows,
so prefer that for a small correction; reset is for republishing a whole file.
Note that a repeating event is one row per date, so a file of 20 lines can be
38 events.

Backups and schema changes:

    make prod-backup                          # consistent snapshot (VACUUM INTO) copied to backups/
    make prod-restore FILE=backups/events-<time>.db

Schema changes are plain SQL files in `internal/store/migrations/NNN_name.sql`, applied
in order by the server at startup and recorded in `schema_version`. Deploying a new
image is how a migration runs in production: Watchtower restarts the container and
the new binary applies whatever is pending before it serves. Never edit a migration
that has been applied somewhere; add the next number. Take `make prod-backup` first.

In both cases the SQLite database lives in the `events-data` volume at
`/data/events.db`. `BASE_URL` must be the public address, because it is
printed inside the curators' secret links.

## Layout

    main.go config.go server.go errors.go templates.go auth.go   wiring, routing, middleware, sessions
    handlers_*.go event_form.go slug.go tags.go                 HTTP handlers, validation (handlers_feed.go: home, upcoming, mine, event, poster)
    templates/                                                  html/template pages; _list.html is the one row markup, _filters.html the filter row
    static/                                                     style.css app.js sw.js manifest icon
    internal/store                                              SQLite (modernc.org/sqlite), migrations
    e2e/                                                        black-box HTTP suite (`go test ./e2e/...`)

## Tests

    go test ./...            # unit: store, slug
    go test ./e2e/... -count=1

## Conventions

- Every form works without JavaScript: success → 303, validation failure → 422
  with the submitted values, wrong role (including no account) → 403.
- Follow never needs a prior login: without a session it
  creates the account first, then acts. Read pages never redirect; without a session
  `/mine` and `/account` show an empty state.
- Times are stored as unix seconds (UTC) and shown in Europe/Athens.
- Event URLs never change after publishing.

## Credits

The app icon is the `calendar-event` glyph from [Tabler Icons](https://tabler.io/icons) (MIT, © Paweł Kuna) on the site's ochre tile.
