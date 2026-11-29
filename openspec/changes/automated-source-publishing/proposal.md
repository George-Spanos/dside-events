# Automated source publishing

## Why

Gigs listed for Nov 23–29 (Spiti Art Bar and others) sat unseen in a weekly watch report:
the watchers ran, but publishing was a manual step, so events were discovered late or missed.
The user directive is that automated sources update the site automatically, while manual scans
stay manual. Weekly cadence plus a manual publish step is the failure being removed.

## What Changes

- Watchers emit snapshot TSV drafts of upcoming shows instead of only reporting.
- New `seed/auto-publish.sh` is chained as a fourth step into the daily
  `dside-venue-watch.service`, after the three watcher steps, so detection and publishing
  happen in the same run.
- A dedicated `automated` poster account is created for automated publishing.
- Its secret link lives in `~/.config/dside-events/auto-publish-link` (mode 0600), never in git.

## Impact

- Spec deltas: `specs/dside-events/spec.md` (added requirements).
- No frontend change; the site, its markup and its text-only design are untouched.
- Watch reports continue to exist and are still readable; they are no longer the only path to
  production.
