# Read project activity by hour

## Purpose

A person can see when sessions were working and inspect the changes merged in a local clock hour. Follow the project page and Feed read described in project-status-at-a-glance-execplan.md. Keep two aligned plots with independent scales and leave missing observations blank.

## Progress

- [x] Trace the existing half-hour samples and merge timestamps.
- [x] Extend the shared project activity read and verify the server, CLI and team tool.
- [x] Render and test the project and Feed on each of the three clients.
- [x] Review the demo pictures and open one draft.

## Decisions and interfaces

Keep activityStartsAt, activityStepMinutes, workingSessionCounts and mergedAts. Align samples to half hours and include the current partial interval. Add mergedItems, each with itemLabel, itemTitle, itemUrl and mergedAt. Count from mergedAts, even when times are equal. Use the optional records only for links. Retry a read rejected for an unknown field with the old selection.

Each platform shares one chart between project and Feed. Use actual instants as hour identities. Intersect the window with local clock hours, include a merge on an hour boundary in the new hour, average only observed session values and draw a break across missing observations. Label local multiples of six hours. Only the project lists selected changes.

## Validation and recovery

Run the codingteam package tests against a disposable database, the dashboard tests, TeaNodeKit tests and Android tests. Check equal times, boundaries, a partial hour, no observations, a half-hour zone, daylight saving, a hundred merges and none. Look at light, dark and largest-text demo captures before and after selecting. Check page scrolling over the plot. The read is additive and needs no migration. Revert the UI independently if necessary.

## Observations and outcome

The previous chart put every merge over the session curve, including coincident changes. The server filters to the last 24 hours, then aligns the start down to the half hour. There are 49 sample positions because both ends can be partial. Project reads retain the item details. Feed snapshots omit that list to avoid storing every title and link on every update.

The first iPhone interaction test showed that a SwiftUI drag could take vertical scrolling away from the page. The project pan recognizer declines vertical motion. Feed only handles taps on the plot, leaving swipes to the card. When the header wraps during a drag, the selected hour follows the distance from the initial position. The tap test covers scrolling, Feed dismissal, project selection by drag and Back from the screen edge.

A Feed card records the day ending at its posting time. The project shows the most recent reading from the last two half hours so the number can survive the first minutes of a new step. Selection always uses readings from that hour alone.

The server, client, team tool and schema tests passed, as did the dashboard, Android and TeaNodeKit activity tests. The demo shows 45 changes with five in the chosen hour. The iPhone screenshot catalog covers both states on the project and the Feed in light and dark appearance and at the largest text size.
