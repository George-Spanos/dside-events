## ADDED Requirements

### Requirement: Automated source publishing
The system SHALL publish events from automated venue sources to production without human action, using the dedicated automated poster account.
#### Scenario: daily watcher run finds new events
- WHEN the daily dside-venue-watch service completes
- THEN snapshot drafts exist for every upcoming show from automated sources
- AND events absent from production are published within the same service run
#### Scenario: event already live under another curator
- WHEN a draft row's normalized title matches an event already on production or in the seed baseline
- THEN the row is filtered out before publishing
- AND no duplicate post is created for a different poster account
### Requirement: Manual curation unchanged
The system SHALL keep the human curator and manual-scan publishing flow unchanged.
#### Scenario: curator posts a manual scan
- WHEN a curator uses their secret link to post an event from a manual source
- THEN the flow and validation are identical to before this change
- AND the automated account never posts manual-source events
### Requirement: No notifications
The system SHALL NOT send notifications of any kind from the publishing pipeline.
#### Scenario: new events are detected
- WHEN the pipeline publishes new events
- THEN no email, push or webhook is emitted
- AND discovery remains via browsing the site and reading watch reports
