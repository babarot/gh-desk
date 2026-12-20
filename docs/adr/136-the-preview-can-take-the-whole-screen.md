# ADR-136: The preview can take the whole screen

## Status

Accepted

## Context

The preview pane shares the screen with the list (ADR-012). On a phone held upright (ADR-134) the screen is tall and narrow, and a description or a diff is read there more than anywhere: a pane of a dozen lines shows a few lines of either, and growing it leaves the list a few rows.

The pane's height is kept in `layout.json` for the next launch (ADR-012). The same gh-desk is opened on a desk and on a phone, and a height that suits one does not suit the other; each set it for the other at its next launch.

## Decision

- An action takes the preview to the whole screen under the header, in place of the list, and back. It works at any width, with the same key; a narrow screen needs it most, but the screen does not change what a key does.
- The whole screen is a level over the list: `esc` steps out of it first (ADR-125's rule for popups, kept for this level that is no popup). The list keeps its cursor and the keys that move it while it is not shown, so the next pull request can be read without leaving the whole screen.
- A mark on the pane's border does the same on a click, so that a phone needs no key for it. On a narrow screen, a pane with more than it shows says so, and a click there does the same.
- A screen too short for the pane keeps the list, as it does with the pane under it.
- The pane's height is kept apart for a narrow screen and a wide one, each set and saved for its own form only. A narrow screen with none set starts from the wide one's. This adds a field to `layout.json`; an older gh-desk ignores it.
- Rejected: the whole screen only on a narrow screen. The same key would do something on a desk only after the window was narrowed.
- Rejected: one height, scaled to the screen. What a pane should show is not a share of the screen; the user sets it where it is used.
- Rejected: the arrows and j/k scrolling the preview on the whole screen. The user chose to keep them moving the list, to read one pull request after another.

## Consequences

- What is drawn under the header, and where a click lands, depends on whether the preview takes the whole screen; the layout the list keeps its cursor in sight by is the one with the list shown, whether or not it is.
- A new part that takes the pane's place (the log viewer, Claude) keeps it under the list, unless it decides to take the whole screen too.
