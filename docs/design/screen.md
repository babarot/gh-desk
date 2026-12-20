# The header and the list

How `internal/tui` lays out the header and the list, and how a click finds what is under it. The rules are in [ADR-134](../adr/134-a-narrow-screen-packs-a-pull-request-into-one-line.md) (the narrow form), [ADR-017](../adr/017-list-columns-are-chosen-how-they-fit-is-not.md) (the columns) and [ADR-119](../adr/119-one-scope-narrows-every-tab.md) (the scope switch).

## Laid out once

The header and the list are each laid out by one function, whose result both the drawing and the mouse read. Nothing else works out where a part of them is.

| Part | Function | Result | Drawn by | Read by the mouse in |
|---|---|---|---|---|
| header | `header` (`narrowHeader` on a narrow screen), [view.go](../../internal/tui/view.go) | `headerPlan`: the lines, and the `cells` of the viewer, the scope switch, each tab shown, the marks either side of the tab, and the events | `render` | `click` (tabs, scope, events), `linkUnder` (viewer) |
| list | `listPlan`, [list.go](../../internal/tui/list.go) | `listPlan`: the line before the rows, which line of which row each line under it shows (`rowLine`), and the line under the rows | `renderList` | `rowLineAt`, under `rowAt` and `linkUnder` |

`listPlan` also keeps the cursor in the rows and scrolls the list. It counts lines, from `rowHeight`, which is one for every row today, so that a row taller than a line would need only to say so. `onScreen` reads it too.

```mermaid
flowchart LR
    H["header()"] --> R["render"]
    H --> C["click, linkUnder"]
    L["listPlan()"] --> RL["renderList"]
    L --> RA["rowLineAt: rowAt, linkUnder"]
    L --> OS["onScreen"]
```

## The narrow form

`narrow()` in [view.go](../../internal/tui/view.go) says whether the screen is narrower than `narrowWidth`. It is read in few places, each drawing a part differently:

- `header`: `narrowHeader`, the tab shown in the middle, and a second line (`headerPlan.more`) with `headerParts`, both on the header's background to the end of the line. `render` draws that line where the list's column header is on a wide screen, so the list keeps the lines it has.
- `renderList`: no column header.
- `layout`: while the preview takes the whole screen (`fullPane`), the pane starts at `fullTop` and the list is not drawn; `listLayout` is the layout with the list shown, which keeps the cursor in sight. `pane.height` is the height of the form the screen is in, and `pane.other` that of the other form, swapped when a resize crosses `narrowWidth` ([ADR-136](../adr/136-the-preview-can-take-the-whole-screen.md)).
- `renderList`: a pull request's row is drawn by `narrowRow` from `narrowFacts`, the parts of the row and where each is, which `linkAt` reads for the link on it: the name alone. `linkUnder` finds no other link on a narrow screen, in the header or the pane ([ADR-138](../adr/138-on-a-narrow-screen-only-the-names-in-the-list-are-links.md)). The parts at the right line up by `narrowParts`, measured once for the rows drawn by `narrowPartsOf`.

The rest of the screen is the same at every width.
