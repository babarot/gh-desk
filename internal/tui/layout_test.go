package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/babarot/gh-desk/internal/model"
	"github.com/babarot/gh-desk/internal/plan"
	"github.com/babarot/gh-desk/internal/runner"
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
			switch {
			case m.narrow():
				if got := cut(line, h.prev) + cut(line, h.next); got != "‹›" {
					t.Fatalf("%d wide: the tab's marks are drawn as %q:\n%s", w, got, line)
				}
				if scoped && !strings.HasPrefix(cut(line, h.scope[1]), "▾ ") {
					t.Fatalf("%d wide: the scope is drawn as %q:\n%s", w, cut(line, h.scope[1]), line)
				}
			case scoped:
				if got := cut(line, h.scope[0]) + cut(line, h.scope[2]); got != "‹›" {
					t.Fatalf("%d wide: the scope's marks are drawn as %q:\n%s", w, got, line)
				}
			default:
				if got := cut(line, h.viewer); got != m.viewerName() {
					t.Fatalf("%d wide: the viewer is drawn as %q:\n%s", w, got, line)
				}
			}
			if el := strings.Split(screen(m), "\n")[h.eventsY]; h.events.w > 0 && !strings.HasPrefix(cut(el, h.events), "✦") {
				t.Fatalf("%d wide: the events are drawn as %q:\n%s", w, cut(el, h.events), el)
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

// A click on the count of the events not seen opens them, after a part
// set apart by " · ", whose dot is two bytes and one cell, and on a narrow
// screen where the parts are cut.
func TestEventsClickWhereTheyAreDrawn(t *testing.T) {
	for _, w := range []int{130, 60, 30} {
		m := startSet(t, testSettings(), w)
		m.tab().asOf = m.set.Now()
		m.notes = []*note{{title: "merged 1"}}
		h := m.header()
		line := strings.Split(screen(m), "\n")[h.eventsY]
		if h.events.w == 0 || !strings.HasPrefix(cut(line, h.events), "✦") {
			t.Fatalf("%d wide: the events are taken at %v, drawn as %q:\n%s", w, h.events, cut(line, h.events), line)
		}
		mouseAt(m, tea.MouseClickMsg{X: h.events.x, Y: h.eventsY, Button: tea.MouseLeft})
		if m.notesAt == nil {
			t.Fatalf("%d wide: a click on ✦ did not open the events:\n%s", w, line)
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

// The pane, however tall it is set, takes no line of the header: on a
// narrow screen its second line stays under the first.
func TestPaneLeavesTheNarrowHeader(t *testing.T) {
	m := start(t, fixture(), keymap.Default())
	m.Update(tea.WindowSizeMsg{Width: 52, Height: 30})
	m.notes = []*note{{title: "merged 1"}}
	m.setPaneHeight(m.height)
	if !m.pane.on || m.layout().pane == 0 {
		t.Fatalf("the pane is not shown: on %v, layout %+v", m.pane.on, m.layout())
	}
	h := m.header()
	lines := strings.Split(screen(m), "\n")
	if got, want := lines[1], ansi.Strip(h.more); got != want || !strings.Contains(got, "✦1") {
		t.Fatalf("line 1 is %q, not the header's second line %q:\n%s", got, want, screen(m))
	}
	if !strings.HasPrefix(lines[2+m.layout().list], "╭") {
		t.Fatalf("the pane does not start under the list:\n%s", screen(m))
	}
}

// On a narrow screen a click on a row's name, author or checks is on the
// link drawn there.
func TestNarrowRowLinksWhereTheyAreDrawn(t *testing.T) {
	m := start(t, fixture(), keymap.Default())
	m.Update(tea.WindowSizeMsg{Width: 52, Height: 30})
	lines := strings.Split(screen(m), "\n")
	y := -1
	for i, l := range lines {
		if strings.Contains(l, "api#12") {
			y = i
			break
		}
	}
	if y < 0 {
		t.Fatalf("api#12 is not on the screen:\n%s", screen(m))
	}
	for _, tt := range []struct{ text, url string }{
		{"api#12", "/acme/api/pull/12"},
		{"alice", "/alice"},
		{"✓", "/acme/api/pull/12/checks"},
	} {
		x := strings.Index(lines[y], tt.text)
		x = len([]rune(lines[y][:x]))
		s, ok := m.linkUnder(x, y)
		if !ok || !strings.HasSuffix(s.url, tt.url) {
			t.Errorf("a click on %q at %d opens %+v, %v; want …%s:\n%s", tt.text, x, s, ok, tt.url, lines[y])
		}
	}
}

// At any narrow width, with a long name, a wide review cell and a row at
// work, a row is never wider than the screen, and its parts are where
// they are taken to be: each at its place, none over another.
func TestNarrowRowFitsAndKeepsItsPlaces(t *testing.T) {
	f := fixture()
	p := f.searches["review"][0]
	p.Key = key("acme", "a-repository-with-a-long-name", 1234)
	p.Reviews = append(p.Reviews, model.Review{Author: "me", State: model.ReviewApproved})
	f.searches["review"][0] = p
	m := start(t, f, keymap.Default())
	for w := 20; w < narrowWidth; w++ {
		m.Update(tea.WindowSizeMsg{Width: w, Height: 30})
		for _, running := range []bool{false, true} {
			delete(m.progress, p.Key)
			if running {
				m.progress[p.Key] = progress{text: "waiting for checks", result: runner.Running}
			}
			for i, l := range strings.Split(screen(m), "\n") {
				if lw := ansi.StringWidth(l); lw > w {
					t.Fatalf("%d wide: line %d is %d wide:\n%s", w, i, lw, l)
				}
			}
			t2 := m.tab()
			for i, r := range m.rows(t2) {
				if r.kind != rowPR {
					continue
				}
				at := 0
				for _, f := range m.narrowFacts(r, m.narrowPartsOf(t2), false, i) {
					if f.x < at {
						t.Fatalf("%d wide, at work %v: %q at %d is over what is before it, to %d", w, running, ansi.Strip(f.text), f.x, at)
					}
					at = f.x + ansi.StringWidth(f.text)
				}
			}
		}
	}
}

// On a narrow screen a popup is as wide as the screen, and the keys at its
// foot are never cut by its frame.
func TestNarrowPopupsTakeTheWidth(t *testing.T) {
	for _, keys := range [][]string{{"enter"}, {"A"}, {"M"}, {"c"}, {"?"}} {
		m := start(t, fixture(), keymap.Default())
		m.Update(tea.WindowSizeMsg{Width: 46, Height: 40})
		press(m, keys...)
		screen(m)
		if m.popupAt.w != 46 {
			t.Errorf("%v: the popup is %d wide on a screen 46 wide", keys, m.popupAt.w)
		}
		if s := screen(m); strings.Contains(s, "· …") || strings.Contains(s, "esc …") {
			t.Errorf("%v: the foot is cut:\n%s", keys, s)
		}
		if s := screen(m); !strings.Contains(s, "esc") {
			t.Errorf("%v: esc is not told:\n%s", keys, s)
		}
	}
}

// On a narrow screen the menu draws an item as a line, and what the one
// under the cursor does under the list, keeping its height as it moves.
func TestNarrowMenuTellsTheItemUnderTheCursor(t *testing.T) {
	m := start(t, fixture(), keymap.Default())
	m.Update(tea.WindowSizeMsg{Width: 52, Height: 40})
	press(m, "enter")
	its := m.menuItems()
	h := len(m.renderMenu())
	for i := range its {
		m.menu.sel = i
		out := m.renderMenu()
		if len(out) != h {
			t.Fatalf("the menu is %d lines on item %d, %d on the first", len(out), i, h)
		}
		s := ansi.Strip(strings.Join(out, "\n"))
		if first := strings.Fields(its[i].about)[0]; !strings.Contains(s, first) {
			t.Errorf("item %d: %q is not told:\n%s", i, its[i].about, s)
		}
	}
}

// On a narrow screen a click on the tab's name opens the list of the tabs,
// and choosing one in it goes there.
func TestTabNameOpensTheTabList(t *testing.T) {
	m := start(t, fixture(), keymap.Default())
	m.Update(tea.WindowSizeMsg{Width: 52, Height: 40})
	h := m.header()
	mouseAt(m, tea.MouseClickMsg{X: h.tabs[0].x + 2, Y: 0, Button: tea.MouseLeft})
	if m.tabList == nil {
		t.Fatalf("a click on the tab's name opened no list:\n%s", screen(m))
	}
	press(m, "j", "enter")
	if m.tabList != nil || m.cur != 1 {
		t.Fatalf("choosing the second tab: list %v, tab %d", m.tabList, m.cur)
	}
}
