# ADR-133: A write is confirmed by a second click on its button

## Status

Accepted
Partly replaced by ADR-137

## Context

ADR-012 keeps every write to GitHub on keys, and ADR-053 keeps it so in popups: the mouse points and moves, and only a key confirms. That was decided for a mouse beside a keyboard, where moving the hand back to the keys costs a moment.

gh-desk is also used from a terminal on a phone, such as Rex on an iPhone, which sends a tap as a click. There the keyboard is on the screen and takes about half of it, so showing it to press `y` hides most of the popup that says what is about to be written. A pull request can be read, selected and opened with taps alone, and then not approved or merged without the keyboard.

Every write but marking done goes through the confirm popup, which reads each pull request again and says what will be done to it (ADR-043, ADR-066, ADR-075). What makes a write safe is that popup, and that it is confirmed on purpose; a key is one way to do it on purpose. ADR-035 already has a page open only on a second click on its link, so that a stray click does nothing.

## Decision

- The confirm popup shows a button that confirms and a button that closes it, while it has something to confirm. It shows none while it reads the pull requests again or while the comment of a close has the focus, as it then asks nothing (ADR-066).
- A click on the button that confirms does not confirm. It makes the button wait, and the button says so. A second click on it while it waits confirms, as the key that confirms does. The wait ends after a while, at any key, and at any other click or turn of the wheel; a click after that waits anew. The button that confirms is placed so that it never takes a cell of the one that closes, even as it changes to say it waits: a click meant to cancel must not confirm. How long it waits is a constant, as in ADR-035.
- A click on the button that closes the popup closes it, as esc does: it writes nothing.
- This holds at every width of the screen, not only on a narrow one.
- Nothing else that writes to GitHub is done with the mouse. Marking done in the inbox, which goes through no confirm popup and cannot be taken back from gh-desk, stays on its key, whether it is chosen in the menu or anywhere else on the screen.
- This replaces, in ADR-012, "Nothing that writes to GitHub (approve, comment, merge, marking done) is done with the mouse; those stay on keys, which are rebindable and shown in the hints." with "Nothing that writes to GitHub is done with the mouse but the second click on the confirm popup's button (ADR-133); the keys stay, rebindable and shown in the hints." In ADR-053, it replaces "the key that confirms a popup which writes stays a key" and "ADR-012's rule that the mouse does not write to GitHub stands whole" with this ADR's rules.
- Rejected: confirming on one click. A stray tap, or one meant for what was under the popup a moment before, would write what cannot be taken back.
- Rejected: the buttons only on a narrow screen. Where a write is confirmed by the mouse would change with the width of the terminal, and a rule that changes with the width has to be learned twice.
- Rejected: marking done on a second click in the menu. It is not confirmed in a popup that says what it acts on, and gh-desk cannot undo it.

## Consequences

- A new kind of write goes through the confirm popup to be confirmed with the mouse at all; one that does not stays on its key.
- The confirm popup's mouse handling takes a click on the button that confirms as a wait unless the button already waits. The tests in [internal/tui/mouse_test.go](../../internal/tui/mouse_test.go) guard the wait, what lets it go, and that clicks off the button confirm nothing.

## Not decided here

- Whether the hints on the key line can be clicked to press their keys, and how a hint that writes is confirmed then.
