# ADR-134: A narrow screen packs a pull request into one line

## Status

Accepted

## Context

gh-desk is also used from a terminal on a phone held upright, such as Rex on an iPhone, which is 45 to 55 columns wide and many lines tall. ADR-017 fits the list to a narrow terminal by leaving out columns while TITLE would be narrower than a minimum. Below about 64 columns only PR and TITLE are left, and TITLE gets what the 24 cells of PR leave: a few words of a title, and nothing of the checks or reviews.

The header has the same trouble. It holds the app's name, the viewer or the scope switch, every tab it has room for and the state of the list (ADR-119). At 48 columns it shows one tab or two, and the scope switch, as wide as its longest value, leaves less.

Columns cost a narrow screen most: each keeps its width on every row, and PR is as wide as the longest name it may hold.

## Decision

- Under a fixed width the screen takes a narrow form. The width is a constant in `internal/tui`, as ADR-014 has such values be, and the form is not a setting. Over it, nothing changes.
- In the narrow form, a pull request's row stays one line, packed rather than in columns: its name, then its title, at the left; its author, its checks and reviews, and its age at the right, the age at the end. The parts at the right line up from row to row, each as wide as the widest of the rows shown, and the author is cut to a few cells. The title takes what is left between them. Where they would leave the name and the title too little, the author goes, and then the rest of them; the name is cut before it pushes anything after it. The list has no column header, and the columns of ADR-017 are not used. A click on the name, the author or the checks opens their page, as on their columns.
- In the narrow form, the header shows only the tab shown, in the middle of the line, between marks that go to the tab before and after it. The viewer, or the scope's value, is at its left, cut to what the tab leaves; which of the tabs it is, at its right. The app's name is not shown: it takes cells and does nothing.
- The scope's value is shown without the marks that step it, since two pairs of marks on one line would not tell which steps what. A click on it opens the list of values; the keys still step it. Its width is that of the longest value, up to a smaller limit than ADR-119's, so the tab does not move as it changes.
- What the header shows of the state of the list (the time of rows from the cache, the events not seen, how many are selected, how many of a search are shown) goes on a second line under it. The line is there even with nothing on it, so that the list does not move as they come and go. Both lines are on the header's background to the end of the line.
- This replaces, in ADR-017, "On a narrow terminal some columns are left out, in a fixed order, while TITLE would otherwise be narrower than a minimum; the other columns keep their widths and TITLE narrows instead." with "Over the width of ADR-134's narrow form, some columns are left out, in a fixed order, while TITLE would otherwise be narrower than a minimum; the other columns keep their widths and TITLE narrows instead."
- Rejected: two lines a row, the title on one and the rest under it. Tried on a phone, the second lines did not line up from row to row and read as clutter; set in columns, they took twice the lines for what one line holds.
- Rejected: one line a row with the name in a column as wide as the longest. A long repository name leaves every title a few words.
- Rejected: a separate screen for a phone. Most of the screen is the same at any width (the preview, the status line, the key line, the popups' text), and keys, popups and mouse handling would each come twice.
- Rejected: the form chosen by a setting. Whether the screen is narrow is what decides how the list fits, as in ADR-017.

## Consequences

- What the header and the list draw, and where a click lands on them, are worked out once for both, so that they do not drift apart as the form changes. [docs/design/screen.md](../design/screen.md) shows how.
- What counts rows on the screen counts lines, so that a form of a row taller than a line needs only to say how tall it is.

## Not decided here

- How the preview and the key line fit a narrow screen. ADR-135 decides the popups.
