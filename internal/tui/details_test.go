package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/babarot/gh-desk/internal/tui/keymap"
)

func TestDetailsFold(t *testing.T) {
	m := start(t, fixture(), keymap.Default())
	body := "Before\n<details><summary>Outer</summary>\n\nout text\n<details open><summary>Inner</summary>in text</details>\n</details>\n<details>no summary</details>\nAfter"
	draw := func() string {
		var got []string
		for _, l := range m.bodyLines(body, 30, "b") {
			got = append(got, ansi.Strip(l.text))
		}
		return strings.Join(got, "\n")
	}
	// Closed unless written open, as GitHub shows them.
	if got, want := draw(), "Before\n▸ Outer\n▸ Details\nAfter"; got != want {
		t.Errorf("closed:\n%s\nwant:\n%s", got, want)
	}
	// Opened, what it holds is indented under it, the inner one open as written.
	m.pane.folded["b/details/0"] = true
	if got, want := draw(), "Before\n▾ Outer\n  out text\n  ▾ Inner\n    in text\n▸ Details\nAfter"; got != want {
		t.Errorf("outer open:\n%s\nwant:\n%s", got, want)
	}
	m.pane.folded["b/details/1"] = true
	if got, want := draw(), "Before\n▾ Outer\n  out text\n  ▸ Inner\n▸ Details\nAfter"; got != want {
		t.Errorf("inner folded:\n%s\nwant:\n%s", got, want)
	}
	// The third is counted after the inner one, folded or not.
	m.pane.folded["b/details/2"] = true
	if got := draw(); !strings.HasSuffix(got, "▾ Details\n  no summary\nAfter") {
		t.Errorf("third open:\n%s", got)
	}
}

func TestDetailsUnbalanced(t *testing.T) {
	m := start(t, fixture(), keymap.Default())
	var got []string
	for _, l := range m.bodyLines("a</details>b\n<details open><summary>S</summary>c", 30, "") {
		got = append(got, ansi.Strip(l.text))
	}
	if s, want := strings.Join(got, "\n"), "a\nb\n▾ S\n  c"; s != want {
		t.Errorf("lines:\n%s\nwant:\n%s", s, want)
	}
}

func TestDetailsFoldInPane(t *testing.T) {
	f := fixture()
	d := f.details[key("acme", "api", 12)]
	d.Body = "<details><summary>Release notes</summary>\n\nHidden line.\n</details>"
	f.details[key("acme", "api", 12)] = d
	m := start(t, f, keymap.Default())
	if s := screen(m); !strings.Contains(s, "▸ Release notes") || strings.Contains(s, "Hidden line.") {
		t.Fatalf("not drawn closed:\n%s", s)
	}
	// A click on its summary opens it, and another closes it.
	x, y := lineOf(t, m, "▸ Release notes")
	mouseAt(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if s := screen(m); !strings.Contains(s, "▾ Release notes") || !strings.Contains(s, "Hidden line.") {
		t.Fatalf("a click did not open it:\n%s", s)
	}
	mouseAt(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if s := screen(m); strings.Contains(s, "Hidden line.") {
		t.Errorf("a second click did not close it:\n%s", s)
	}
	// A click on what it holds closes it too.
	mouseAt(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	x, y = lineOf(t, m, "Hidden line.")
	mouseAt(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if s := screen(m); strings.Contains(s, "Hidden line.") || !strings.Contains(s, "▸ Release notes") {
		t.Errorf("a click on what it holds did not close it:\n%s", s)
	}
	// The fold is kept for this pull request only.
	if _, ok := m.pane.folded["desc/acme/api#12/details/0"]; !ok {
		t.Errorf("the fold is not kept per pull request: %v", m.pane.folded)
	}
}

func TestDetailsClickClosesTheInnermost(t *testing.T) {
	f := fixture()
	d := f.details[key("acme", "api", 12)]
	d.Body = "<details open><summary>Outer</summary>\n\nOuter line.\n<details open><summary>Inner</summary>Inner line.</details>\n</details>"
	f.details[key("acme", "api", 12)] = d
	m := start(t, f, keymap.Default())
	x, y := lineOf(t, m, "Inner line.")
	mouseAt(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if s := screen(m); strings.Contains(s, "Inner line.") || !strings.Contains(s, "Outer line.") || !strings.Contains(s, "▸ Inner") {
		t.Fatalf("a click in the inner one did not close it alone:\n%s", s)
	}
	x, y = lineOf(t, m, "▸ Inner")
	mouseAt(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	x, y = lineOf(t, m, "Outer line.")
	mouseAt(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if s := screen(m); strings.Contains(s, "Outer line.") || !strings.Contains(s, "▸ Outer") {
		t.Errorf("a click in the outer one did not close it:\n%s", s)
	}
}

func TestDetailsClickScrollsBackToTheSummary(t *testing.T) {
	f := fixture()
	d := f.details[key("acme", "api", 12)]
	d.Body = "<details open><summary>Long</summary>\n\n" + strings.Repeat("Line.\n\n", 40) + "Last.\n</details>"
	f.details[key("acme", "api", 12)] = d
	m := start(t, f, keymap.Default())
	m.pane.scroll = 30
	if s := screen(m); strings.Contains(s, "Long") {
		t.Fatalf("the summary is in sight before the click:\n%s", s)
	}
	x, y := lineOf(t, m, "Line.")
	mouseAt(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if s := screen(m); !strings.Contains(s, "▸ Long") {
		t.Errorf("the summary is out of sight after the click:\n%s", s)
	}
}
