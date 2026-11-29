# dside-events

Event discovery for Athens: a text-only, browse-first site listing upcoming gigs and shows.
Accounts are anonymous and keyed by secret links (no passwords, no signup). Curators publish
via those links; there is no client-side build step and no imagery.

Invariants that constrain this change:
- Browse-first discovery: users find events by visiting the site, never via a feed.
- No notifications ever: the pipeline emits no email, push or webhook, by design.
- No imagery, no build step: content is plain text; the site is served without a bundler.
