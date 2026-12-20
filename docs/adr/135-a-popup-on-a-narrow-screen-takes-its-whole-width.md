# ADR-135: A popup on a narrow screen takes its whole width

## Status

Accepted

## Context

ADR-134 gives the list and the header a narrow form for a terminal on a phone held upright, 45 to 55 columns wide, and leaves the popups out. A popup kept one of two widths (ADR-125) and a margin either side, so at 52 columns it was 44 wide. The menu's column of what each item does was left a few cells, and every item wrapped to four or five lines, half of them out of sight. The keys at the foot of a popup were cut where they met the frame, among them `esc`, the one way out with a keyboard.

The narrow header shows only the tab shown (ADR-134), and its marks either side reach the tab before and after it. Reaching any other tab with a finger took a press for each tab between.

## Decision

- On a screen under ADR-134's width, every popup is as wide as the screen. This replaces, in ADR-125, "A popup is one of two widths, narrow for a short list to choose from and wide for anything to read or write, and popups that lead from one to another are the same width where they can be." with "Over the width of ADR-134's narrow form, a popup is one of two widths, narrow for a short list to choose from and wide for anything to read or write, and popups that lead from one to another are the same width where they can be."
- The keys a popup tells at its foot are broken into lines between keys, never cut, so that what closes it is always in sight. This holds at any width.
- A list whose items say what each does has no room for it beside them on a narrow screen: an item is a line, and what the one under the cursor does is under the list, in as many lines as the longest takes, so that the popup does not change height as the cursor moves.
- On a narrow screen, a click on the tab's name in the header opens a list of the tabs to go to. It moves nothing by itself: a choice in it is a list's choice, the same as in any popup (ADR-053, ADR-125).
- Rejected: a margin kept either side on a narrow screen. A few columns is what a popup has least of there.
- Rejected: the narrow header showing every tab's number in place of the list. With the viewer and the tab shown, there is no room for them at 45 columns, and a number does not say what a tab is.

## Consequences

- A popup must lay out its lines for any width down to the narrowest screen, since it can no longer count on the width of ADR-125's constants there.
- A new list popup whose items carry text beside them follows the menu: that text goes under the list on a narrow screen.

## Not decided here

- How the preview and the key line fit a narrow screen.
