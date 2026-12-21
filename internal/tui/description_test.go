package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/babarot/gh-desk/internal/model"
	"github.com/babarot/gh-desk/internal/tui/chat"
	"github.com/babarot/gh-desk/internal/tui/keymap"
)

func TestMarkdownLines(t *testing.T) {
	m := start(t, fixture(), keymap.Default())
	body := "## Why\n\nUploads gave up on a `502`.\n\n" +
		"- retry up to five times, waiting twice as long each time\n- [x] tests pass\n- [ ] tried on staging\n\n" +
		"> quoted\n\n```go\nwait := time.Second\n```\n\n| code | retry |\n|---|---|\n| 502 | yes |\n| 404 | no |"
	var got []string
	for _, l := range m.bodyLines(body, 30, "") {
		got = append(got, ansi.Strip(l.text))
	}
	want := []string{
		"Why",
		"Uploads gave up on a 502.",
		"",
		"• retry up to five times,",
		"  waiting twice as long each",
		"  time",
		"☑ tests pass",
		"☐ tried on staging",
		"",
		"┃ quoted",
		"",
		" wait := time.Second  go ",
		"",
		"code │ retry",
		"─────┼──────",
		"502  │ yes  ",
		"404  │ no   ",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("lines:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// A line does not start with the comma after code, nor with a Japanese
// full stop; each goes down with what comes before it. A line does not
// end with an opening bracket; it goes down with what comes after it. The
// lines of a list item stay under its text.
func TestWrapKeepsWhatMayNotStartOrEndALine(t *testing.T) {
	m := start(t, fixture(), keymap.Default())
	for _, tc := range []struct {
		body  string
		width int
		want  []string
	}{
		{"through `validator.ts`, then `open.ts`", 20, []string{"through", "validator.ts, then", "open.ts"}},
		{"読み込みを直しました。", 20, []string{"読み込みを直しまし", "た。"}},
		{"あいうえ（かき）", 10, []string{"あいうえ", "（かき）"}},
		{"あいうえ「かき」", 10, []string{"あいうえ", "「かき」"}},
		{"1. see `a.go`, `b.go`, and `c.go`", 11, []string{"1. see", "   a.go,", "   b.go,", "   and c.go"}},
	} {
		var got []string
		for _, l := range m.markdownLines(tc.body, tc.width) {
			got = append(got, ansi.Strip(l.text))
		}
		if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
			t.Errorf("%q at %d:\n%s\nwant:\n%s", tc.body, tc.width, strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
		}
	}
}

// A table wider than the pane narrows its widest column, so that every
// column shows; what does not fit in a cell is cut with "…". A column is
// not narrowed below minColumn, and what is still too wide is cut at the
// edge.
func TestTableNarrowsItsWidestColumn(t *testing.T) {
	m := start(t, fixture(), keymap.Default())
	body := "| step | note | done |\n|---|---|---|\n| 1 | " + strings.Repeat("long text ", 6) + "| yes |"
	for _, tc := range []struct {
		width int
		want  []string
	}{
		{30, []string{
			"step │ note             │ done",
			"─────┼──────────────────┼─────",
			"1    │ long text long … │ yes",
		}},
		{20, []string{
			"step │ note       │…",
			"─────┼────────────┼…",
			"1    │ long text… │…",
		}},
	} {
		var got []string
		for _, l := range m.markdownLines(body, tc.width) {
			got = append(got, strings.TrimRight(ansi.Strip(l.text), " "))
		}
		if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
			t.Errorf("at %d:\n%s\nwant:\n%s", tc.width, strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
		}
	}
}

func TestPlainDescriptionIsAsWritten(t *testing.T) {
	m := start(t, fixture(), keymap.Default())
	m.set.PlainDescription = true
	got := ansi.Strip(m.bodyLines("## Why\n- [x] `go test`", 40, "")[1].text)
	if got != "- [x] `go test`" {
		t.Errorf("line = %q, want it as written", got)
	}
}

func TestDescriptionPaneParts(t *testing.T) {
	f := fixture()
	d := f.details[key("acme", "api", 12)]
	d.Body += strings.Repeat("\n\nMore about the retries.", 6)
	f.details[key("acme", "api", 12)] = d
	m := start(t, f, keymap.Default())
	if s := screen(m); !strings.Contains(s, "▾ description") || !strings.Contains(s, "│ status    open") {
		t.Fatalf("no parts or facts:\n%s", s)
	}
	// ] goes to the checks; z folds the part the pane starts in.
	press(m, "]")
	if !strings.Contains(screen(m), "│ ▾ checks (1)") || strings.Contains(screen(m), "▾ description") {
		t.Fatalf("] did not go to the checks:\n%s", screen(m))
	}
	press(m, "z")
	if !strings.Contains(screen(m), "▸ checks (1)") || strings.Contains(screen(m), "✓ test") {
		t.Errorf("z did not fold the checks:\n%s", screen(m))
	}
	// A click on a part's header folds or unfolds it.
	press(m, "[")
	x, y := lineOf(t, m, "▾ description")
	mouseAt(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if !strings.Contains(screen(m), "▸ description") || strings.Contains(screen(m), "Retry failed requests.") {
		t.Errorf("a click did not fold the description:\n%s", screen(m))
	}
}

func TestNarrowPaneHasFactsAbove(t *testing.T) {
	m := start(t, fixture(), keymap.Default())
	m.Update(tea.WindowSizeMsg{Width: 90, Height: 40})
	// Room for the facts, the merge line among them, and the first part.
	m.resizePane(m.pane.height + 2)
	s := screen(m)
	if strings.Contains(s, " │ status") {
		t.Fatalf("a column of facts at 90 cells:\n%s", s)
	}
	_, facts := lineOf(t, m, "│ status    open")
	_, parts := lineOf(t, m, "▾ description")
	if facts > parts {
		t.Errorf("the facts are under the parts:\n%s", s)
	}
}

func TestClickFactOpensItsPage(t *testing.T) {
	f := fixture()
	f.searches["review"][0].Labels = []string{"good first issue"}
	m := start(t, f, keymap.Default())
	click := func(s string) {
		t.Helper()
		x, y := lineOf(t, m, s)
		clickTwice(m, x+1, y)
	}
	click("@core")
	click("good first issue")
	click("+40 −3 · 2 files")
	click("status") // has no page
	want := []string{
		"https://github.com/orgs/acme/teams/core",
		`https://github.com/acme/api/pulls?q=is%3Apr+is%3Aopen+label%3A%22good+first+issue%22`,
		"https://github.com/acme/api/pull/12/files",
	}
	if strings.Join(f.browsed, " ") != strings.Join(want, " ") {
		t.Fatalf("browsed %q, want %q", f.browsed, want)
	}
}

func TestFactsWrapAndCountWhatIsCut(t *testing.T) {
	f := fixture()
	f.searches["review"][0].HeadRef = "babarot/fix-the-retry-that-gave-up-too-early"
	m := start(t, f, keymap.Default())
	if s := screen(m); !strings.Contains(s, "branch    babarot/fix-the-retry-th │") || !strings.Contains(s, "│           at-gave-up-too-early ") {
		t.Fatalf("the branch is not wrapped:\n%s", s)
	}
	// Six lines left in the pane: the last says what is cut.
	press(m, "-", "-", "-", "-", "-", "-")
	if s := screen(m); !strings.Contains(s, "│ +2 more") {
		t.Errorf("no count of the facts cut:\n%s", s)
	}
}

func TestCheckOrderPutsFailedFirst(t *testing.T) {
	cs := []model.Check{
		{Name: "test", State: model.CheckSuccess},
		{Name: "CodeQL", State: model.CheckPending},
		{Name: "lint", State: model.CheckFailure},
		{Name: "build", State: model.CheckSuccess},
		{Name: "deploy", State: model.CheckError},
	}
	var got []string
	for _, c := range checkOrder(cs) {
		got = append(got, c.Name)
	}
	if want := "lint deploy CodeQL test build"; strings.Join(got, " ") != want {
		t.Errorf("order = %q, want %q", strings.Join(got, " "), want)
	}
}

func TestClickTitleLineOpensThePROrItsAuthor(t *testing.T) {
	f := fixture()
	m := start(t, f, keymap.Default())
	x, y := lineOf(t, m, "│ #12 Add retries")
	clickTwice(m, x+3, y)
	x, y = lineOf(t, m, "alice │ status")
	clickTwice(m, x+1, y)
	// The title itself has no page.
	x, y = lineOf(t, m, "│ #12 Add retries")
	clickTwice(m, x+8, y)
	want := []string{"https://github.com/acme/api/pull/12", "https://github.com/alice"}
	if strings.Join(f.browsed, " ") != strings.Join(want, " ") {
		t.Fatalf("browsed %q, want %q", f.browsed, want)
	}
}

// A comment in the pane's comments part is drawn from its Markdown, as
// the description is.
func TestCommentIsDrawn(t *testing.T) {
	f := fixture()
	d := f.details[key("acme", "api", 12)]
	d.Comments = []model.Comment{{Author: "dave", Body: "## Timeout\n\n- [x] covered by `wait`"}}
	f.details[key("acme", "api", 12)] = d
	m := start(t, f, keymap.Default())
	press(m, "+", "+", "+", "+", "+", "+")
	if s := screen(m); !strings.Contains(s, "☑ covered by wait") || strings.Contains(s, "## Timeout") {
		t.Errorf("the comment was not drawn from its Markdown:\n%s", s)
	}
	m.set.PlainDescription = true
	if s := screen(m); !strings.Contains(s, "- [x] covered by `wait`") {
		t.Errorf("the comment was not shown as written:\n%s", s)
	}
}

func TestChatAnswerIsDrawnFromMarkdown(t *testing.T) {
	m := start(t, fixture(), keymap.Default())
	c := kept(t, "", chat.Turn{Text: "## Verdict\n\n**Safe** to merge, see [the docs](https://example.com).\n\n- `go test` passes"})
	var got []string
	for _, l := range m.chatLines(c, 40) {
		got = append(got, ansi.Strip(l))
	}
	want := []string{
		"  ⏺ Verdict",
		"    Safe to merge, see the docs.",
		"",
		"    • go test passes",
		"",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("lines:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// The branches open their pages.
func TestClickBranchOpensItsPage(t *testing.T) {
	f := fixture()
	m := start(t, f, keymap.Default())
	press(m, "+", "+", "+", "+", "+", "+")
	x, y := lineOf(t, m, "branch    retries")
	clickTwice(m, x+11, y)
	x, y = lineOf(t, m, "→ main")
	clickTwice(m, x+3, y)
	want := []string{"https://github.com/acme/api/tree/retries", "https://github.com/acme/api/tree/main"}
	if strings.Join(f.browsed, " ") != strings.Join(want, " ") {
		t.Fatalf("browsed %q, want %q", f.browsed, want)
	}

	// A fork's head branch is in the fork; with its repository gone,
	// the branch opens nothing.
	for _, c := range []struct{ repo, want string }{{"alice/api", "https://github.com/alice/api/tree/retries"}, {"", ""}} {
		f = fixture()
		f.searches["review"][0].HeadRepo = c.repo
		m = start(t, f, keymap.Default())
		press(m, "+", "+", "+", "+", "+", "+")
		x, y = lineOf(t, m, "branch    retries")
		clickTwice(m, x+11, y)
		if strings.Join(f.browsed, " ") != c.want {
			t.Fatalf("head in %q: browsed %q, want %q", c.repo, f.browsed, c.want)
		}
	}
}

func TestBranchURL(t *testing.T) {
	m := start(t, fixture(), keymap.Default())
	if got, want := m.branchURL("acme/api", "babarot/fix #1"), "https://github.com/acme/api/tree/babarot/fix%20%231"; got != want {
		t.Errorf("branchURL = %q, want %q", got, want)
	}
}

// The name on the pane's top border opens the pull request, anywhere on
// it; the rest of the border still resizes the pane.
func TestClickPaneBorderName(t *testing.T) {
	f := fixture()
	m := start(t, f, keymap.Default())
	x, y := lineOf(t, m, "acme/api#12 ·")
	clickTwice(m, x+1, y)
	clickTwice(m, x+9, y)
	want := []string{"https://github.com/acme/api/pull/12", "https://github.com/acme/api/pull/12"}
	if strings.Join(f.browsed, " ") != strings.Join(want, " ") {
		t.Fatalf("browsed %q, want %q", f.browsed, want)
	}
	if m.dragging {
		t.Fatal("a click on the name started a resize")
	}
	mouseAt(m, tea.MouseClickMsg{X: x - 3, Y: y, Button: tea.MouseLeft})
	if !m.dragging {
		t.Fatal("a click on the border beside the name did not start a resize")
	}
}

// The diff tab's first line links what the overview's facts do.
func TestClickDiffMetaOpensItsPages(t *testing.T) {
	f := fixture()
	m := start(t, f, keymap.Default())
	press(m, "v")
	click := func(s string, dx int) {
		t.Helper()
		x, y := lineOf(t, m, s)
		clickTwice(m, x+dx, y)
	}
	click("retries → main", 1)
	click("retries → main", 11)
	click("@core", 1)
	want := []string{"https://github.com/acme/api/tree/retries", "https://github.com/acme/api/tree/main", "https://github.com/orgs/acme/teams/core"}
	if strings.Join(f.browsed, " ") != strings.Join(want, " ") {
		t.Fatalf("browsed %q, want %q", f.browsed, want)
	}
}

// A comment's author opens their page, an app's for a bot.
func TestClickCommentAuthor(t *testing.T) {
	f := fixture()
	d := f.details[key("acme", "api", 12)]
	d.Comments = []model.Comment{{Author: "dave", Body: "Looks good."}, {Author: "octo-bot[bot]", Body: "Deployed."}}
	f.details[key("acme", "api", 12)] = d
	m := start(t, f, keymap.Default())
	press(m, "+", "+", "+", "+", "+", "+", "+", "+")
	x, y := lineOf(t, m, "● dave")
	clickTwice(m, x+3, y)
	x, y = lineOf(t, m, "● octo-bot[bot]")
	clickTwice(m, x+3, y)
	want := []string{"https://github.com/dave", "https://github.com/apps/octo-bot"}
	if strings.Join(f.browsed, " ") != strings.Join(want, " ") {
		t.Fatalf("browsed %q, want %q", f.browsed, want)
	}
}

// The author of the unread comment a notification is about opens their
// page.
func TestClickUnreadCommentAuthor(t *testing.T) {
	f := fixture()
	m := start(t, f, keymap.Default())
	press(m, "4", "a", "j")
	x, y := lineOf(t, m, "❝ dave")
	clickTwice(m, x+3, y)
	if want := "https://github.com/dave"; strings.Join(f.browsed, " ") != want {
		t.Fatalf("browsed %q, want %q", f.browsed, want)
	}
}

// A shortcode in prose, bold text and a table is drawn as its emoji; one
// in code, or one with no emoji, stays as written.
func TestShortcodesAreDrawnAsEmoji(t *testing.T) {
	m := start(t, fixture(), keymap.Default())
	for _, tc := range []struct{ body, want string }{
		{"Fixed :bug: in **:rocket: deploy**", "Fixed 🐛 in 🚀 deploy"},
		{"- :+1: and :tada:", "• 👍 and 🎉"},
		{"see `:smile:` and :shipit:", "see :smile: and :shipit:"},
		{"10:30:00 at a:b", "10:30:00 at a:b"},
		{"| a |\n|---|\n| :white_check_mark: `:x:` |", "a\n──────\n✅ :x:"},
	} {
		var got []string
		for _, l := range m.markdownLines(tc.body, 40) {
			got = append(got, strings.TrimRight(ansi.Strip(l.text), " "))
		}
		if strings.Join(got, "\n") != tc.want {
			t.Errorf("%q:\n%s\nwant:\n%s", tc.body, strings.Join(got, "\n"), tc.want)
		}
	}
	got := ansi.Strip(m.bodyLines("```\n:smile:\n```", 40, "")[0].text)
	if !strings.Contains(got, ":smile:") {
		t.Errorf("code block line = %q, want the shortcode as written", got)
	}
}

// A title is drawn with its shortcodes as emoji, and the filter finds it
// by either; the title itself stays as written, for rules and Claude.
func TestTitleShortcodes(t *testing.T) {
	if got := shownTitle(":sparkles: Add `:x:` retries"); got != "✨ Add `:x:` retries" {
		t.Errorf("shownTitle = %q", got)
	}
	p := model.PR{Key: key("acme", "api", 1), Title: ":bug: Fix retries", Author: "alice"}
	for _, f := range []string{":bug:", "🐛", "🐛 fix", "fix retries alice", ""} {
		if !matches(p, f) {
			t.Errorf("filter %q does not match %q", f, p.Title)
		}
	}
	if matches(p, ":rocket:") {
		t.Errorf("filter :rocket: matches %q", p.Title)
	}
	if got := safePR(p).Title; got != p.Title {
		t.Errorf("loaded title = %q, want it as written", got)
	}
}
