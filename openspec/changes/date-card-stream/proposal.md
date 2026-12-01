## Why

The home view is impractical when nothing is coming: Upcoming renders a single sentence inside an empty two-column grid, and "what am I following on a given date" requires cross-reading two separate day lists. A single date-organized card stream keeps the view legible at zero events and makes following visible per date.

## What Changes

- **BREAKING** (layout, not URLs): the home page drops the two-column My feed | Upcoming layout. It becomes one chronological stream where each Athens day renders as one flat, hairline-bordered date card containing that day's event rows.
- Each event row inside a card keeps its Follow / Hide plain-form toggles (hidden rows are removed from the stream, per existing behavior).
- Each day header inside a card carries a "yours" count: how of that day's events the visitor follows (option A + count; folded into A during decision).
- Empty state: when no events exist at all, the stream renders one empty date card for today carrying the existing empty-state copy, so the view never collapses to a bare sentence in a vanished grid.
- `/upcoming` and `/mine` keep their current roles and templates; only the home page (`/`) changes.
- No imagery, no shadows, no width media queries, no new accent color — the Printed Programme system (DESIGN.md) is binding.

## Capabilities

### New Capabilities

- `home-date-stream`: the home page renders one chronological date-card stream with per-day follow counts and a non-empty empty state.

### Modified Capabilities

<!-- None: /upcoming and /mine requirements are unchanged; day grouping and follow toggles already specified behavior are reused as-is. -->
