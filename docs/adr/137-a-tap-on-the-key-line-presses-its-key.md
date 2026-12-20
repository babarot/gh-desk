# ADR-137: A tap on the key line presses its key

## Status

Accepted

## Context

The key line at the foot of the screen tells the keys of what has the focus: the ways in, and the keys nothing else on the screen tells (ADR-024, ADR-125). On a phone, a key is pressed by showing the keyboard, which takes about half of the screen (ADR-133); what the key line tells, such as opening the menu, closing a popup or opening the keys, then costs a keyboard shown and hidden again for one key.

The mouse points and moves, and writes to GitHub only through a second click on the confirm popup's button (ADR-012, ADR-133). Marking done in the inbox, which no popup confirms, stays on its key.

## Decision

- A tap on a part of the key line presses the key it tells, as the keyboard would, at any width. Every part that names a key can be tapped; a part that names none, such as how many questions are kept, does nothing.
- A popup open does not take a tap on the key line as a click outside it (ADR-053): the line belongs to the screen, and the tap presses the key in the popup, as the keyboard does.
- A tap writes to GitHub no more than a click does. The key that confirms the confirm popup waits for a second tap, sharing the wait of its button (ADR-133). A key that would write with no popup to confirm it, marking done, is refused on a tap with the reason, as the menu refuses it on a click.
- This replaces, in ADR-133, "Nothing else that writes to GitHub is done with the mouse." with "Nothing else that writes to GitHub is done with the mouse but a second tap on the key that confirms, in the key line (ADR-137)." In ADR-053, it replaces "A click outside the popup closes it, as esc does." with "A click outside the popup closes it, as esc does, but one on the key line, which presses its key (ADR-137)."
- Rejected: keeping the key line to the keyboard. On a phone it is the shortest way to the keys it tells.
- Rejected: a tap on the key that confirms confirming at once. It is a write that cannot be taken back, which a single stray tap must not make.

## Consequences

- A key the line tells must be one that can be pressed from its name; [internal/tui/keytap_test.go](../../internal/tui/keytap_test.go) presses every default key, and the named keys a config file may set, from its name, and guards the wait and the refusal.
- A new key that writes with no popup to confirm it is refused on a tap, as marking done is.
