# ADR-138: On a narrow screen, only the names in the list are links

## Status

Accepted

## Context

A click on a link waits for a second click on it before the page opens (ADR-035). Links are many: a pull request's name, its author and its checks in the list, the viewer in the header, the name at the right of the preview's edge, and the facts of the preview (ADR-013).

On a phone a tap is the click, and a finger covers several cells. On a narrow screen a row packs its name, its author and its checks into one line, and the preview's facts sit beside the parts a tap folds, so a tap meant to pick a row or fold a part lands on a link often. The link then waits and says so, and the next tap meant for the row opens a page in the browser.

## Decision

- Under the width of the narrow form, a pull request's name in the list is the only link. A tap on its author or its checks, on the viewer in the header, or anywhere in the preview, including the facts and the name at its edge, opens no page.
- The name stays a link, opened on a second tap as ADR-035 says: it is the page most often wanted, and `o` opens it as well.
- At the width of the wide form every link stays.
- This is about links, the parts of the screen a tap lands on while meant for something else. Choosing to open a page in the menu of enter, or with `o`, is an action asked for and stays at every width.
- This replaces, in ADR-013, "A fact that has a page opens it in the browser on a click, as ADR-012 lets the mouse open pages." (its "on a click" read as "on a second click" by ADR-035) with "A fact that has a page opens it in the browser on a second click, as ADR-012 lets the mouse open pages, on a screen as wide as the wide form (ADR-138)." In ADR-035, it replaces "This holds for every link the mouse can open" with "This holds for every link the mouse can open, and on a narrow screen there are fewer (ADR-138)".
- Rejected: keeping every link and relying on the second click. A wrong tap still makes the link wait and covers it with the word that it waits, and the next tap meant for the row opens a page.
- Rejected: dropping every link on a narrow screen. The name of a pull request is what a tap on a phone most often wants to open, and the row has room enough for it to be hit on purpose.

## Consequences

- A link added to the screen is a link at the wide form's width only, unless it is a pull request's name in the list. `linkUnder` in [internal/tui/mouse.go](../../internal/tui/mouse.go) decides it, and the test in [internal/tui/layout_test.go](../../internal/tui/layout_test.go) guards that no other part of a narrow screen is a link.
