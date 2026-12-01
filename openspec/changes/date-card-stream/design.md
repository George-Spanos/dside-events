## Context

Home today is `homePage` (`handlers_feed.go`) rendering two `DayList`s through the `daylist` template into a `.columns` grid (`templates/home.html`). Rows are programme lines: 6ch time | details | Follow/Hide form (`templates/_list.html`, `.row-toggle`). DESIGN.md binds the visual system: no shadows at rest, no imagery, no width media queries, one accent, three border weights, working forms. The anti-reference is the imagery card grid — a hairline-bordered text card is a different object and is permitted.

## Goals / Non-Goals

**Goals:**
- One date-card stream on `/` that reads well at zero events.
- "What I follow on a date" visible per card, without cross-reading columns.
- Keep every control a plain form; keep `daylist`'s row structure inside cards.

**Non-Goals:**
- Changing `/upcoming`, `/mine`, the event page, or follow/hide semantics (whole-series, per PRODUCT.md).
- Pagination, imagery, shadows, breakpoints, new colors, new vocabulary.

## Decisions

1. **Cards on the home page only.** `/upcoming` stays a plain day list: it is the full-list landing page for tag queries where card chrome adds nothing. Reusing `daylist` inside a card wrapper on home avoids a second row implementation.
2. **Card = `<section class="daycard">` with 1px Fold Line border.** Depth and emphasis come from rule weight and fill only (Flat-By-Default). No shadow, no fill change; radius stays 0 (Squared Field: buttons are the only 4px elements).
3. **Per-day count wording follows the counter convention** (`_follow.html`: "Nobody yet is not news"): a day with follows says "1 of 3 yours" style copy; a day with none says nothing. Counted per rendered row, so hidden events (absent from Upcoming) never count.
4. **Empty state is a server-rendered card for today.** `home` renders the stream with one `DayGroup{Label: "", Date: today, Events: nil}`-shaped card whose body is the existing `Empty`/`MineEmpty` copy — chosen over a separate empty template so the structure never forks.
5. **The `.columns` grid and the My feed section are deleted from home, not kept behind a flag.** Clean cutover; `mineEmpty` copy moves to the empty card. The signed-out "what Follow does" sentence must survive (it is the only place it is stated).
6. **No-breakpoint compliance:** cards are full-width blocks stacked with the existing spacing scale; on wide screens the stream stays one column capped by `--measure`. A grid of side-by-side cards would need imagery or density the text-only rows don't justify, and risks the card-grid anti-reference.

## Risks / Trade-offs

- [Home loses the at-a-glance "my next events" column] → Mitigated by per-day counts and toggle state in the same stream; `/mine` remains the dedicated list. Founder accepted in direction choice.
- [A bordered container per day could read as app-chrome cards] → Mitigated by hairline Fold Line only, no fill, no radius, rows unchanged inside.
- [Tag-filtered home (`/?tag=…`) in a card stream] → Same stream; the tag filter row and empty copy are unchanged, cards simply hold the filtered days.

## Migration Plan

Single deploy; templates and handler change together. Rollback is reverting the change. No data, URL, or store changes.

## Open Questions

None.
