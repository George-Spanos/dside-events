# dside-events specification

Event discovery platform for Athens. Concerts, theater, films and more.

This file consolidates the concept, and restrictions on the MVP.

## 1. Product essence

**Problem statement**: Me and many artists dislike the promo and content they have to do on social media. Most artists do not want to promote and create content constantly.
Most individuals just want to discover events that might interest them.

**MVP restrictions**

- Two types of users, users and power users.
- Power users - Curators/artists - People we know, whitelisted, created by hand with the CLI, which prints their secret login link.
- No images no videos. All content is text with links to external content (up to 3 links per event). ex musical content related to the event, link to a theater script brief etc.
- No spam. A single post per event.
- Events have tags. Tags are a specific defined list.
- Users - Attendees - anonymous accounts. The first Follow of an event creates the account in a cookie; no sign-up, no email, no personal data. A secret link on the account page carries it to another device. Lose the cookie and the link, lose the list.
- Simple UI - essentially our app is 
  - a home page: the events of the next five Athens days as one list of date cards, one card per day, each card showing how many of that day's events you follow.
  - a full list of upcoming events.
  - a list/calendar of events you follow.
  - an event details view.
  - an event create/edit view.
  - an account view (secret link, forget device, delete).
- No metrics.
- One post per event; editing yes, reposting no. Slug/URL immutable.
- Hiding an event stays private; nobody else sees it.
- Following an event is public: the event shows how many follow it.
- Posters are curators; the events they post never name them. Attribution stays in the database and on the poster's own page, linked only from their account.
- No notifications. Users should open the app to see updates.
- App should be a PWA.
- Everyone browses without an account; pressing Follow starts one.

### Design direction (founder, firm)
- As simple and non-obstructive as possible. **Old internet feel.**
- Designed for mobile-first, responsive design. 
- The UI is essentially two lists: what's coming (the next five days) and what you follow.
  Click an event → its info page. THAT'S IT.
- Minimal CSS: system font stack, underlined text links, no cards/shadows/hero. Motion only as a
  response to an action or a move between pages, 200 ms at most, none on load, off under reduced motion.
  Filters are plain text links, not chip widgets. No images anywhere.

## 2. Stack 

**Go single static binary + SQLite + server-rendered HTML (html/template) + vanilla JS.**
No JS framework, no build step, no npm.

- use std lib whenever possible.
- keep code simple and adhere to google go principles.
- Deploy: docker image with a respective volume for sqlite.

## 3. Verification

Create an e2e suite that tests ALL features.

# Skills

The AI agents should use the following skills and always work with subagents: 
1. Allium Skills
2. Frontend Design
3. Superpowers
