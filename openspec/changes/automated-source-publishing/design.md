# Design

## Architecture

```
watchers ──► seed/drafts/auto/<source>.tsv ──► seed/auto-publish.sh ──► production
```

### Watcher draft emission

Each automated source writes a full, idempotent snapshot per run to
`seed/drafts/auto/<source>.tsv` — one row per show date, covering every upcoming show known
to that source. The snapshot is not an increment: re-running a watcher reproduces the same
file for unchanged input. Sold-out rows are skipped. The more-com source excludes Spiti Art
Bar rows: Spiti is owned solely by the mood-spiti source, which prevents cross-source
duplicates at the emission layer.

### Publishing

`seed/auto-publish.sh` iterates the draft files and runs `seed/seed.sh <link> <filtered-draft>` for
each. The secret link is read from `~/.config/dside-events/auto-publish-link` (0600, never
committed). Deduplication is **per-poster** server-side: `/new` validation rejects a duplicate
(curator, title, day) with 422 (`checkDuplicate` / `EventsByPosterBetween`), which only covers the
posting account itself. Because the automated curator is a different poster from the human curator,
the server check does **not** reject events already live under the human account. The cross-curator
guard is a **fresh-row filter** applied in `auto-publish.sh` before publishing: each draft is
reduced to rows whose normalized title (casefold + collapse whitespace) is absent from the
known-title baseline — anchor text of every `href="/e/…"` link on
`https://events.dside.studio/upcoming` plus the first column of every `seed/*.tsv`. Only the
filtered rows are posted (via a temp copy; the draft is never modified in place), and the summary
reports the filtered count. After a successful publish, the full draft moves to
`seed/auto-<source>-<YYYY-MM>.tsv`, which becomes the committed baseline for that source and month.

Title-spelling variants across sources can still double-post the same real-world event **once**;
from the second run the pipeline self-heals, because the same `automated` curator re-posting the
same title+day now hits its own per-poster 422. A venue+date match was rejected as an alternative:
it would require fetching every live event page, a cost disproportionate to this residual.

### Service wiring

`seed/auto-publish.sh` is the fourth `ExecStart` step in `dside-venue-watch.service`,
chained after the three watcher steps so the daily run emits drafts and publishes them in one
pass.

## Accepted noise

Title-spelling variants across sources can double-post the same real-world event **once** (e.g. a
band styled differently by two venues). This is accepted, not automated away: from the second run
the pipeline self-heals via the per-poster 422, and any residual is caught by human review of the
site and reports.

## Constraints and failure posture

- **No notifications** is a hard project invariant: the pipeline emits no email, push or
  webhook at any point.
- A missing link file makes `seed/auto-publish.sh` exit 0: the pipeline stays inert until the
  `automated` curator is provisioned, without failing the service.
- One failing source never blocks the others: each source's publish attempt is independent.
