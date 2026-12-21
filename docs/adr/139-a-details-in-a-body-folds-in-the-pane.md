# ADR-139: A details in a description or a comment folds in the pane

## Status

Accepted

## Context

ADR-020 turns the HTML in a description or a comment into Markdown before it is drawn, and a tag that has no Markdown form goes while its text stays. `<details>` is such a tag, so what GitHub shows folded under its summary is drawn in full. Bots fold long text this way: Renovate's release notes, a coverage report's file list, a CI log. In the pane such a comment buries the description and the comments after it, though GitHub shows it as one line.

The pane's parts (the description, the checks, the comments) already fold, by key and by click (ADR-013).

## Decision

This replaces, in ADR-020, "a tag that has a Markdown form becomes it, and other tags go while their text stays" for `<details>`, outside a table.

- A `<details>` in a description or a comment drawn from its Markdown is drawn as its summary, which folds and unfolds as a part's header does, by the same key and click. What it holds is drawn under it, indented, while it is unfolded. One inside another folds on its own.
- It starts folded unless it was written `<details open>`, as GitHub shows it.
- Its fold is kept for that pull request until gh-desk quits, unlike a part's fold, which holds for every pull request: a `<details>` is the content of one pull request, not a part every pull request has.
- One inside a table is read as text of its cell, as other tags are: a cell is one line.
- `description.style = "plain"` still shows the body as written, with no fold.
- [`internal/tui/details_test.go`](../../internal/tui/details_test.go) holds the cases above.

## Consequences

- A `<details>` becomes a header among the pane's lines, so the keys that go to a part's header or fold the one in sight reach it too.
- A fold is found by the order of the `<details>` in its body. When a description is edited to add or remove one before it, the fold may move to another one.
