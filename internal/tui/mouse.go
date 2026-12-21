package tui

import (
	"cmp"
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/babarot/gh-desk/internal/model"
)

// The mouse points: it picks a tab or a row, folds a group with a click,
// opens a pull request with a double click, opens a page in the browser
// with a second click on its link, scrolls, resizes the preview pane by
// its top edge, and picks in a popup or closes it. Nothing that writes to
// GitHub is done with it, but a second click on the confirm popup's
// button. See ADR-012, ADR-035, ADR-053 and ADR-133.

const (
	// minPaneHeight is the fewest lines the pane is shown with.
	minPaneHeight = 6
	// minListLines are the fewest lines the list keeps beside the pane
	// on a tall screen; see listKeeps.
	minListLines = 5
	// doubleClick is how soon a second click on the same row opens it.
	doubleClick = 500 * time.Millisecond
	// wheelLines is how far a turn of the wheel scrolls.
	wheelLines = 3
	// armedFor is how long a link clicked once waits for the click that
	// opens it.
	armedFor = 3 * time.Second
)

// spot is a link on the screen: the page it opens, and the cells x to
// x+w of line y it is drawn in. row is the row of the list it is on, -1
// off the list.
type spot struct {
	url     string
	x, y, w int
	row     int
}

// armed is a link clicked once, which a click on it before until opens.
type armed struct {
	spot
	until time.Time
}

// disarmMsg comes when a link clicked once may have stopped waiting.
type disarmMsg struct{}

// click is a left click on a row of the list.
type click struct {
	tab, row int
	at       time.Time
}

// mouse routes a mouse message. A popup takes it before what is behind
// it; see popupMouse. The filter being typed takes none.
func (m *Model) mouse(msg tea.MouseMsg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.MouseMotionMsg:
		if m.dragging {
			// The pane ends over the status and key lines, so its top
			// border at y leaves it this many lines inside.
			m.setPaneHeight(m.height - 4 - msg.Y)
		}
		return nil
	case tea.MouseReleaseMsg:
		if m.dragging {
			m.dragging = false
			return m.savePane()
		}
		return nil
	}
	// Anything but a click on the link waiting for its second click
	// leaves it.
	prev := m.armed
	m.armed = nil
	// A tap on the key line presses the key it tells, popup open or not:
	// the line is outside any popup, and is no click outside it.
	if c, ok := msg.(tea.MouseClickMsg); ok && c.Button == tea.MouseLeft && c.Y == m.height-1 {
		if h, ok := m.keyHintAt(c.X); ok && h.key != "" {
			return m.tapKey(h.key)
		}
	}
	if cmd, ok := m.popupMouse(msg); ok {
		return cmd
	}
	if m.filtering {
		return nil
	}
	if m.logMouse(msg) {
		return nil
	}
	// Pointing at the list or the header above the claude pane goes back
	// to them, as the list takes no keys while the pane is shown.
	var back tea.Cmd
	if m.claudeShown() && msg.Mouse().Y < m.paneTop(m.layout()) {
		back = m.closeChat()
	}
	switch msg := msg.(type) {
	case tea.MouseWheelMsg:
		return tea.Batch(back, m.wheel(msg))
	case tea.MouseClickMsg:
		if msg.Button != tea.MouseLeft {
			return back
		}
		return tea.Batch(back, m.listClick(msg.X, msg.Y, prev))
	}
	return back
}

// top is the first line under the header and the filter.
func (m *Model) top() int {
	if m.filterLine() {
		return 2
	}
	return 1
}

func (m *Model) wheel(msg tea.MouseWheelMsg) tea.Cmd {
	step := 0
	switch msg.Button {
	case tea.MouseWheelDown:
		step = 1
	case tea.MouseWheelUp:
		step = -1
	default:
		return nil
	}
	l := m.layout()
	if top := m.paneTop(l); l.pane > 0 && msg.Y >= top {
		if !m.claudeOpen {
			m.pane.scroll = max(0, m.pane.scroll+step*wheelLines)
		} else if c := m.chat(); c != nil {
			// A chat's scroll counts up from its end.
			c.scroll = max(0, c.scroll-step*wheelLines)
		}
		return nil
	}
	return m.moveTo(m.tab().sel + step)
}

// paneTop is the line of the pane's top border.
func (m *Model) paneTop(l layout) int {
	if m.fullPane() {
		return m.fullTop()
	}
	return m.top() + 1 + l.list
}

// listClick is a click on the list screen. One on a link waits for a
// second there to open its page; see clickLink.
func (m *Model) listClick(x, y int, prev *armed) tea.Cmd {
	if s, ok := m.linkUnder(x, y); ok {
		m.lastClick = click{}
		var cmd tea.Cmd
		if s.row >= 0 {
			cmd = m.moveTo(s.row)
		}
		return tea.Batch(cmd, m.clickLink(s, prev))
	}
	if y == 0 {
		h := m.header()
		switch {
		case h.prev.has(x):
			return m.switchTab(m.cur - 1)
		case h.next.has(x):
			return m.switchTab(m.cur + 1)
		}
		if h.eventsY == 0 && h.events.has(x) {
			m.lastClick = click{}
			m.openNotes()
			return nil
		}
		if cmd, ok := m.scopeClick(h, x); ok {
			m.lastClick = click{}
			return cmd
		}
		for i, s := range h.tabs {
			if s.has(x) {
				if m.narrow() {
					// The narrow header shows the tab shown alone: its
					// name opens the list of them all.
					m.lastClick = click{}
					m.openTabList()
					return nil
				}
				return m.switchTab(h.from + i)
			}
		}
		return nil
	}
	if h := m.header(); y == h.eventsY && h.events.has(x) {
		m.lastClick = click{}
		m.openNotes()
		return nil
	}
	l := m.layout()
	if top := m.paneTop(l); l.pane > 0 && y == top {
		// The border carries the pane's tabs and, at its right end, the
		// mark that takes the preview to the whole screen and back;
		// anywhere else on it starts a resize, but on the whole screen.
		if !m.claudeOpen && !m.logInPane() && m.fullMarkAt(x) {
			m.lastClick = click{}
			m.pane.full = !m.pane.full
			return m.ensure()
		}
		if p, _, ok := m.currentPR(); ok && !m.claudeOpen {
			ws := []int{lipgloss.Width(" overview "), lipgloss.Width(" " + m.diffTabName(p) + " ")}
			if i := spanAt(ws, len(tabGap), x-2); i >= 0 {
				if mode := []paneMode{paneOverview, paneDiff}[i]; mode != m.pane.mode {
					m.pane.toggleMode()
					return m.ensure()
				}
				return nil
			}
		}
		m.dragging = !m.pane.full
		return nil
	}
	// A click on a file tab of the diff shows it; one on the header of a
	// part, or of a file of the diff, folds it, and one on what an open
	// <details> holds folds that.
	if top := m.paneTop(l); l.pane > 0 && y > top {
		if m.claudeOpen {
			return nil
		}
		r := y - top - 1
		if room := l.pane - 2; r == room-1 && m.paneMore(room) > 0 {
			m.lastClick = click{}
			m.pane.full = true
			return m.ensure()
		}
		if m.pane.mode == paneDiff && r == m.pane.tabRow {
			// The pane's border and a space come before its lines.
			m.clickFileTab(x - 2)
			return nil
		}
		if m.pane.mode == paneOverview && r < len(m.pane.folds) && m.pane.folds[r] != "" {
			m.foldDetails(m.pane.folds[r])
			return nil
		}
		if r < len(m.pane.heads) && m.pane.heads[r] != "" {
			if m.pane.mode == paneOverview {
				m.pane.folded[m.pane.heads[r]] = !m.pane.folded[m.pane.heads[r]]
			} else if p, _, ok := m.currentPR(); ok {
				m.foldFile(p, m.pane.heads[r])
			}
		}
		return nil
	}
	i, ok := m.rowAt(y, l)
	if !ok {
		return nil
	}
	// A click on a group folds or unfolds it, as one on a header of the
	// pane does.
	if rs := m.rows(m.tab()); rs[i].kind == rowGroup {
		m.lastClick = click{}
		cmd := m.moveTo(i)
		return tea.Batch(cmd, m.openRow(rs[i]))
	}
	now := m.set.Now()
	double := m.lastClick.tab == m.cur && m.lastClick.row == i && now.Sub(m.lastClick.at) < doubleClick
	m.lastClick = click{tab: m.cur, row: i, at: now}
	cmd := m.moveTo(i)
	if double {
		m.lastClick = click{}
		if r, ok := m.current(); ok {
			return tea.Batch(cmd, m.openRow(r))
		}
	}
	return cmd
}

// clickLink opens the page of the link s when it is the one prev waits
// on, and otherwise makes s wait for a second click, so that a stray
// click does not throw the user out to the browser.
func (m *Model) clickLink(s spot, prev *armed) tea.Cmd {
	now := m.set.Now()
	if prev != nil && prev.spot == s && now.Before(prev.until) {
		return m.browseURL(s.url)
	}
	m.armed = &armed{spot: s, until: now.Add(armedFor)}
	return m.after(armedFor, disarmMsg{})
}

// disarm lets go of a link whose wait is over.
func (m *Model) disarm() {
	if m.armed != nil && !m.set.Now().Before(m.armed.until) {
		m.armed = nil
	}
}

// drawArmed draws "open?" over the link waiting for its second click, while
// the same link is still where it was clicked.
func (m *Model) drawArmed(lines []string) []string {
	a := m.armed
	if a == nil || !m.set.Now().Before(a.until) || a.y >= len(lines) {
		return lines
	}
	if s, ok := m.linkUnder(a.x, a.y); !ok || s != a.spot {
		return lines
	}
	// On the background of what it is drawn over, as place leaves none.
	style := m.st.peach.Bold(true)
	switch {
	case a.y == 0:
		style = style.Background(m.st.header.GetBackground())
	case a.row >= 0:
		rs := m.rows(m.tab())
		if bg, ok := m.rowBackground(rs[a.row].pr.Key, a.row == m.tab().sel); ok {
			style = style.Background(bg.GetBackground())
		}
	}
	// Only the word is underlined, not the rest of the link's cells.
	label := ansi.Truncate("open?", a.w, "…")
	lines[a.y] = place(lines[a.y], style.Underline(true).Render(label)+style.Render(spaces(a.w-lipgloss.Width(label))), a.x)
	return lines
}

// linkUnder is the link drawn at x, y of the list screen: the viewer in
// the header, a link of the pane, or a pull request's name or author in
// the list. On a narrow screen, a pull request's name in the list is the
// only link (ADR-138).
func (m *Model) linkUnder(x, y int) (spot, bool) {
	l := m.layout()
	inPane := l.pane > 0 && y >= m.paneTop(l)
	if y == 0 && !m.narrow() {
		if v := m.header().viewer; v.has(x) {
			return spot{url: m.webURL(m.viewer), x: v.x, y: y, w: v.w, row: -1}, true
		}
		return spot{}, false
	}
	if y == 0 || inPane && m.narrow() {
		return spot{}, false
	}
	if top := m.paneTop(l); inPane {
		r := y - top - 1
		if y == top && !m.claudeOpen {
			if p, _, ok := m.currentPR(); ok {
				for _, k := range m.hintLinks(p, lipgloss.Width(m.paneTabs(p))) {
					if spanAt([]int{k.w}, 0, x-k.x) == 0 {
						return spot{url: k.url, x: k.x, y: y, w: k.w, row: -1}, true
					}
				}
			}
			return spot{}, false
		}
		if y == top || m.claudeOpen || m.pane.mode == paneDiff && r == m.pane.tabRow || r >= len(m.pane.links) {
			return spot{}, false
		}
		for _, k := range m.pane.links[r] {
			// The pane's border and a space come before its lines.
			if spanAt([]int{k.w}, 0, x-2-k.x) == 0 {
				return spot{url: k.url, x: 2 + k.x, y: y, w: k.w, row: -1}, true
			}
		}
		return spot{}, false
	}
	at, ok := m.rowLineAt(y, l)
	if !ok {
		return spot{}, false
	}
	if s, ok := m.linkAt(at, x); ok {
		s.y, s.row = y, at.row
		return s, true
	}
	return spot{}, false
}

// linkAt is the link at x on line at of a row: its pull request's name,
// its author or its checks, as the PR, AUTHOR and CI columns draw them, or
// as narrowFacts places them on a narrow screen.
func (m *Model) linkAt(line rowLine, x int) (spot, bool) {
	t := m.tab()
	rs := m.rows(t)
	i := line.row
	if i >= len(rs) || rs[i].kind != rowPR {
		return spot{}, false
	}
	if m.narrow() {
		for _, f := range m.narrowFacts(rs[i], m.narrowPartsOf(t), i == t.sel, i) {
			fx := rowLead + f.x
			w := min(lipgloss.Width(f.text), m.width-fx)
			if f.url != "" && spanAt([]int{w}, 0, x-fx) == 0 {
				return spot{url: f.url, x: fx, w: w}, true
			}
		}
		return spot{}, false
	}
	p := rs[i].pr
	at := rowLead
	for _, c := range m.columns(t) {
		switch c.id {
		case "pr":
			name := fmt.Sprintf("%s#%d", m.repoName(p), p.Key.Number)
			w := min(lipgloss.Width(name), c.width)
			if spanAt([]int{w}, 0, x-at) == 0 {
				return spot{url: m.prURL(p), x: at, w: w}, true
			}
		case "author":
			a := m.author(p)
			w := min(lipgloss.Width(a.text), c.width)
			if a.url != "" && spanAt([]int{w}, 0, x-at) == 0 {
				return spot{url: a.url, x: at, w: w}, true
			}
		case "ci":
			// The mark stands for the checks once they are read.
			w := min(lipgloss.Width(m.cell("ci", rs[i], false, i)), c.width)
			if p.HeavyRead() && p.Checks != "" && spanAt([]int{w}, 0, x-at) == 0 {
				return spot{url: m.prURL(p) + "/checks", x: at, w: w}, true
			}
		}
		at += c.width + 2
	}
	return spot{}, false
}

// prURL is a pull request's web page.
func (m *Model) prURL(p model.PR) string {
	return cmp.Or(p.URL, m.webURL(fmt.Sprintf("%s/pull/%d", p.Key.Repository(), p.Key.Number)))
}

// webURL is a page on the GitHub host.
func (m *Model) webURL(path string) string {
	return "https://" + cmp.Or(m.set.Host, "github.com") + "/" + path
}

// rowAt is the row of the list on line y, as renderList draws it.
func (m *Model) rowAt(y int, l layout) (int, bool) {
	at, ok := m.rowLineAt(y, l)
	return at.row, ok
}

// rowLineAt is the line of a row on line y of the screen, as renderList
// draws it.
func (m *Model) rowLineAt(y int, l layout) (rowLine, bool) {
	p := m.listPlan(m.tab(), l.list)
	y -= m.top() + 1
	if p.note != "" {
		y--
	}
	if p.loading || y < 0 || y >= len(p.lines) {
		return rowLine{}, false
	}
	return p.lines[y], true
}

// spanAt is the index of the span x falls in, for spans of widths ws set
// gap apart from 0; -1 when it falls in none.
func spanAt(ws []int, gap, x int) int {
	at := 0
	for i, w := range ws {
		if x >= at && x < at+w {
			return i
		}
		at += w + gap
	}
	return -1
}

// resizePane sets the pane's height from a key and keeps it.
func (m *Model) resizePane(h int) tea.Cmd {
	if !m.pane.on || m.layout().pane == 0 {
		return nil
	}
	m.setPaneHeight(h)
	return m.savePane()
}

// setPaneHeight sets the pane's height within what the screen has room
// for: the list keeps listKeeps(rest), as layout leaves it.
func (m *Model) setPaneHeight(h int) {
	rest := m.height - 3 - m.top()
	m.pane.height = max(min(h, rest-listKeeps(rest)-2), minPaneHeight)
}

// listKeeps is how many of rest lines the list keeps however tall the
// pane is set: minListLines, or a third on a screen too short for that,
// so that the pane is not squeezed below minPaneHeight there.
func listKeeps(rest int) int {
	return min(minListLines, rest/3)
}

// savePane keeps the pane's height for the next launch, away from the
// screen; a failure only costs the next launch the height.
func (m *Model) savePane() tea.Cmd {
	if m.set.Layout == nil {
		return nil
	}
	h, narrow, lay, log := m.pane.height, m.pane.narrow, m.set.Layout, m.log
	return func() tea.Msg {
		if err := lay.SavePreviewHeight(h, narrow); err != nil {
			log.Warn("could not keep the pane's height", "err", err.Error())
		}
		return nil
	}
}

// popupBox is where the popup shown was last drawn.
type popupBox struct{ x, y, w, h int }

// boxAt is where overlay draws popup from line top of a screen width wide.
func boxAt(popup []string, top, width int) popupBox {
	if len(popup) == 0 {
		return popupBox{}
	}
	w := lipgloss.Width(popup[0])
	return popupBox{x: max((width-w)/2, 0), y: top, w: w, h: len(popup)}
}

func (b popupBox) has(x, y int) bool {
	return x >= b.x && x < b.x+b.w && y >= b.y && y < b.y+b.h
}

// pointer is what the mouse keeps of a popup with a cursor: the item each
// line of its box shows, and the item the last mouse input clicked.
type pointer struct {
	// items are by the line of the box, -1 on one that shows none.
	items []int
	// clicked is the item of the last click, while hit says the last
	// mouse input was that click.
	clicked int
	hit     bool
}

// noItems is n lines of a popup's body that show no item.
func noItems(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = -1
	}
	return out
}

// boxItems are the items of the lines of a box scrollBox drew h lines tall
// with a foot of feet lines, from the owners of its body's lines and the
// first line it drew: the top edge, the body shown, then the foot.
func boxItems(owner []int, top, h, feet int) []int {
	items := []int{-1}
	for j := top; j < len(owner) && len(items) < h-1-feet; j++ {
		items = append(items, owner[j])
	}
	return items
}

// popupMouse gives mouse input to the popup shown, in the order keys go to
// them; ok is false with none. Each takes it as listMouse or scrollMouse
// does, and acts within ADR-012 and ADR-133: what writes to GitHub stays
// on its key, but a second click on the confirm popup's button.
// The text being written takes none, so a click does not throw it away.
func (m *Model) popupMouse(msg tea.MouseMsg) (cmd tea.Cmd, ok bool) {
	p, open := m.openPopup()
	if !open {
		return nil, false
	}
	if p.mouse != nil {
		if cmd, took := p.mouse(msg); took {
			return cmd, true
		}
	}
	switch {
	case p.list != nil:
		return m.popupListMouse(p, msg), true
	case p.body != nil:
		m.popupBodyMouse(p, msg)
	}
	return nil, true
}

// listMouse is mouse input on a popup with a cursor at *sel over n items.
// The wheel moves the cursor, and a click on an item puts the cursor on
// it; one more click on it gives run, so that a stray click runs nothing.
// A click outside the popup gives closed.
func (m *Model) listMouse(msg tea.MouseMsg, p *pointer, sel *int, n int) (run, closed bool) {
	hit := p.hit
	p.hit = false
	switch msg := msg.(type) {
	case tea.MouseWheelMsg:
		switch msg.Button {
		case tea.MouseWheelDown:
			*sel = min(*sel+1, max(n-1, 0))
		case tea.MouseWheelUp:
			*sel = max(*sel-1, 0)
		}
	case tea.MouseClickMsg:
		if msg.Button != tea.MouseLeft {
			return false, false
		}
		if !m.popupAt.has(msg.X, msg.Y) {
			return false, true
		}
		r := msg.Y - m.popupAt.y
		if r >= len(p.items) || p.items[r] < 0 || p.items[r] >= n {
			return false, false
		}
		i := p.items[r]
		run = hit && p.clicked == i && *sel == i
		*sel, p.clicked, p.hit = i, i, !run
	}
	return run, false
}

// scrollMouse is mouse input on a popup that scrolls from line *top: the
// wheel scrolls it, and a click outside it gives closed.
func (m *Model) scrollMouse(msg tea.MouseMsg, top *int) (closed bool) {
	switch msg := msg.(type) {
	case tea.MouseWheelMsg:
		switch msg.Button {
		case tea.MouseWheelDown:
			// Kept within the body when it is drawn.
			*top += wheelLines
		case tea.MouseWheelUp:
			*top = max(*top-wheelLines, 0)
		}
	case tea.MouseClickMsg:
		return msg.Button == tea.MouseLeft && !m.popupAt.has(msg.X, msg.Y)
	}
	return false
}

// scopeClick is a click at x on the header h's scope switch: its marks step
// to the value before and after, as < and > do, and its name opens the
// scope chooser, as O does. ok is false off the switch.
func (m *Model) scopeClick(h headerPlan, x int) (tea.Cmd, bool) {
	switch {
	case h.scope[0].has(x):
		return m.stepScope(-1), true
	case h.scope[1].has(x):
		return m.openChooser(), true
	case h.scope[2].has(x):
		return m.stepScope(1), true
	}
	return nil, false
}
