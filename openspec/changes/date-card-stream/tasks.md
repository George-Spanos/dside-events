## 1. Home handler

- [x] 1.1 In `handlers_feed.go`, change `home` to build one merged chronological `DayList` of upcoming rows (toggle rows, morph) plus a per-day followed count per rendered row; when no events exist, build the single empty-today card with the existing empty copy (`mineEmpty` when signed out, `Empty` otherwise). Verify: `go build ./...`
- [x] 1.2 Compute per-day follow counts server-side (count of rendered rows in that `DayGroup` that are Following) and expose on the day group passed to templates. Verify: `go test ./...`

## 2. Templates and styles

- [x] 2.1 Rewrite `templates/home.html` to render the card stream: one `<section class="daycard">` per day with the day heading, the per-day "yours" count (silent at zero, per the counter convention), and the existing `daylist` rows inside; delete the `.columns` two-column layout and My feed section, keeping the filters row and the signed-out Follow explanation in the empty card. Verify: rendered HTML shows one stream, no `.columns`
- [x] 2.2 Add `.daycard` styling to `static/style.css`: 1px `--rule` border, no shadow, no radius, stacked full-width cards on the existing spacing scale; no media queries; verify both light and dark themes. Verify: visual check at phone and desktop widths
- [x] 2.3 Confirm `templates/_list.html` `daylist` partial is reused unchanged inside cards and `/upcoming` (`templates/feed.html`) still renders the plain list. Verify: `/upcoming` unchanged in browser or e2e

## 3. Verification

- [x] 3.1 Run `go test ./...` and the e2e suite (`e2e/`); update any home-page assertions that cited the two-column layout, keeping their spec citations. Verify: all green
- [x] 3.2 Browser check of `/` seeded (`make seed` or existing dev.db): cards per day, count in header, follow toggle works, hide removes the row, empty state shows one card when no events. Verify: observed behavior matches specs/home-date-stream
