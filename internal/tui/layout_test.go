package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/babarot/gh-desk/internal/plan"
	"github.com/babarot/gh-desk/internal/tui/keymap"
)

// cut is the cells s of line l.
func cut(l string, s cells) string { return ansi.Cut(l, s.x, s.x+s.w) }

// A click on a part of the header acts on the part drawn there, at every
// width: the header is laid out once for both.
func TestHeaderClicksWhatItDraws(t *testing.T) {
	for _, scoped := range []bool{false, true} {
		for w := 40; w <= 140; w += 7 {
			set := moreTabs()
			if scoped {
				set, _ = scopedBy(ScopeOwner, "")
				set.Tabs = moreTabs().Tabs
			}
			m := startSet(t, set, w)
			h := m.header()
			line := headerLine(m)
			for i, s := range h.tabs {
				if got, want := cut(line, s), ansi.Strip(m.tabLabel(h.from+i)); got != want {
					t.Fatalf("scoped %v, %d wide: tab %d is drawn as %q at %v, not %q:\n%s", scoped, w, h.from+i, got, s, want, line)
				}
			}
			if scoped {
				if got := cut(line, h.scope[0]) + cut(line, h.scope[2]); got != "‹›" {
					t.Fatalf("%d wide: the scope's marks are drawn as %q:\n%s", w, got, line)
				}
			} else if got := cut(line, h.viewer); got != m.viewerName() {
				t.Fatalf("%d wide: the viewer is drawn as %q:\n%s", w, got, line)
			}
			if h.events.w > 0 && !strings.HasPrefix(cut(line, h.events), "✦") {
				t.Fatalf("%d wide: the events are drawn as %q:\n%s", w, cut(line, h.events), line)
			}
			// Clicking the last tab shown shows it.
			last := len(h.tabs) - 1
			mouseAt(m, tea.MouseClickMsg{X: h.tabs[last].x, Y: 0, Button: tea.MouseLeft})
			if m.cur != h.from+last {
				t.Fatalf("scoped %v, %d wide: a click on tab %d showed tab %d", scoped, w, h.from+last, m.cur)
			}
		}
	}
}

// A click on a line of the list is on the row drawn there, however the
// list is scrolled, and with a line before the rows or under them.
func TestListClicksWhatItDraws(t *testing.T) {
	check := func(name string, m *Model) {
		t.Helper()
		lines := strings.Split(screen(m), "\n")
		rs := m.rows(m.tab())
		l := m.layout()
		found := 0
		for y := range lines {
			i, ok := m.rowAt(y, l)
			if !ok {
				continue
			}
			found++
			if r := rs[i]; r.kind == rowPR && !strings.Contains(lines[y], fmt.Sprintf("#%d", r.pr.Key.Number)) {
				t.Fatalf("%s: line %d is taken as %s:\n%s", name, y, r.pr.Key, lines[y])
			}
		}
		if found == 0 {
			t.Fatalf("%s: no line of the list is taken as a row:\n%s", name, screen(m))
		}
	}

	set := excluding(plan.Rule{Name: "carol's", Authors: []string{"carol"}})
	set.Tabs[0].Sections = reviewSections()
	m := startSource(t, withCarol(), set)
	m.Update(tea.WindowSizeMsg{Width: 130, Height: 18})
	check("a full list", m)
	for range len(m.rows(m.tab())) {
		press(m, "j")
	}
	check("scrolled to its end", m)

	m = start(t, fixture(), keymap.Default())
	m.tab().err = fmt.Errorf("GitHub is down")
	check("an error before the rows", m)
}
