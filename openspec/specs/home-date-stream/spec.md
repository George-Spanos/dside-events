# home-date-stream Specification

## Purpose
Governs the home page (`/`): one chronological stream of date cards so the view stays legible when nothing is coming and makes what the visitor follows on a given date directly visible.

## Requirements

### Requirement: Home renders one date-card stream

The home page SHALL render upcoming events as a single chronological stream in which each Athens day that has events is rendered as one date card: a flat container bounded by a 1px hairline rule, headed by the day heading, containing that day's event rows. Each event row inside a card SHALL keep the programme-row structure and its Follow and Hide controls as plain HTML forms.

#### Scenario: Days become cards
- **WHEN** the home page is requested and events exist on two different upcoming days
- **THEN** the page shows one card per day in chronological order, each card containing only its own day's event rows

#### Scenario: Rows keep toggles
- **WHEN** a signed-out visitor views an event row inside a date card
- **THEN** the row carries a Follow button and a Hide button that each submit a plain HTML form, and the page is fully functional with JavaScript disabled

### Requirement: Per-day follow count on each card

Each date card SHALL state in its header how many of that day's rendered events the visitor follows (including events hidden from Upcoming being excluded), so the visitor can see what they are following on that date without cross-referencing another list.

#### Scenario: Count reflects follows
- **WHEN** a visitor follows one of three events shown on one date card
- **THEN** that card's header indicates one followed event of that day, and the other cards are unaffected

#### Scenario: No follows on a day
- **WHEN** a visitor follows none of a card's events
- **THEN** the card header states no followed events for that day (it does not pretend a count of zero is news)

### Requirement: Empty state never collapses the stream

When no upcoming events exist, the home page SHALL still render the stream structure: a single empty date card for the current Athens day carrying the existing empty-state copy (with the signed-out explanation of Follow when there is no session). The home page SHALL NOT render as a bare sentence in an empty grid.

#### Scenario: No events at all
- **WHEN** the store has no events on or after Athens midnight today
- **THEN** the home page shows one date card for today whose body is the empty-state message

### Requirement: My feed column is removed from home

The home page SHALL no longer render a separate My feed column or a two-column layout; following state on home is expressed by row toggles and the per-day counts. The `/mine` page SHALL continue to list followed, past, and hidden events unchanged.

#### Scenario: Two columns are gone
- **WHEN** the home page is requested
- **THEN** the response contains a single event stream and no side-by-side My feed / Upcoming sections

#### Scenario: Mine page unaffected
- **WHEN** a signed-in visitor opens `/mine`
- **THEN** the page lists their upcoming followed events, past events, and hidden events with a "Show again" control, as before
