package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// tabList is the popup that lists the tabs, opened from the tab's name in
// the narrow header, which shows only the tab shown.
type tabList struct {
	// sel is the tab under the cursor.
	sel int
	pointer
}

// openTabList opens the list of the tabs on the tab shown.
func (m *Model) openTabList() {
	m.tabList = &tabList{sel: m.cur}
}

// tabListSpec is the list of the tabs as the shared popup layer reads it.
func (m *Model) tabListSpec() popupSpec {
	l := m.tabList
	return popupSpec{
		draw:       m.renderTabList,
		list:       &popupList{sel: &l.sel, n: len(m.tabs), ptr: &l.pointer, choose: m.chooseTab, chooseWords: "go to"},
		closeWords: "cancel",
		close:      func() { m.tabList = nil },
	}
}

// chooseTab goes to the tab under the list's cursor and closes it.
func (m *Model) chooseTab() tea.Cmd {
	i := m.tabList.sel
	m.tabList = nil
	return m.switchTab(i)
}

// renderTabList draws the list of the tabs: each with its key, its name
// and its count, as the header names it, and the tab shown marked.
func (m *Model) renderTabList() ([]string, int) {
	st, l := m.st, m.tabList
	w := m.popupWidth(false)
	inner := w - 4
	l.sel = min(max(l.sel, 0), len(m.tabs)-1)
	var lines []string
	items := noItems(1)
	for i := range m.tabs {
		cursor, mark := "  ", "  "
		if i == l.sel {
			cursor = st.blue.Render("▎") + " "
		}
		if i == m.cur {
			mark = st.blue.Render("•") + " "
		}
		line := cursor + mark + st.sub1.Render(strings.TrimSpace(ansi.Strip(m.tabLabel(i))))
		if i == l.sel {
			line = onBackground(line, st.sel, inner)
		}
		lines = append(lines, fit(line, inner))
		items = append(items, i)
	}
	lines = append(lines, "")
	foot := keyLines(st, inner, m.popupFootParts(m.tabListSpec())...)
	lines = append(lines, foot...)
	items = append(items, noItems(1+len(foot)+1)...)
	l.items = items
	return box(st, "tabs", lines, w), -1
}
