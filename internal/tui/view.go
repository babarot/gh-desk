package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/babarot/gh-desk/internal/tui/keymap"
)

// View draws the screen.
func (m *Model) View() tea.View {
	s, cur := m.render()
	v := tea.NewView(s)
	// The terminal's own cursor, not one drawn: an input method shows the
	// text being composed where it is.
	v.Cursor = cur
	v.AltScreen = true
	// Clicks, the wheel, and dragging the pane's edge; see mouse.go.
	v.MouseMode = tea.MouseModeCellMotion
	return v
}

// render draws the screen and says where the cursor of the input being
// typed in is, nil when nothing is.
func (m *Model) render() (string, *tea.Cursor) {
	if m.width == 0 || m.height == 0 {
		return "", nil
	}
	var b strings.Builder
	var cur *tea.Cursor
	h := m.header()
	b.WriteString(h.line + "\n")
	filterY := 1
	if m.narrow() {
		// The narrow header's second line takes the place of the column
		// header, which a narrow list has none of.
		b.WriteString(h.more + "\n")
		filterY = 2
	}
	if m.filterLine() {
		if m.filtering {
			cur = tea.NewCursor(min(lipgloss.Width("/ "+m.filter), max(m.width-1, 0)), filterY)
		}
		// Cut to the width, as a line that wraps moves every row under it.
		b.WriteString(fit(m.renderFilter(), m.width) + "\n")
	}
	l := m.layout()
	if !m.fullPane() {
		m.renderList(&b, l.list)
	}
	switch {
	case l.pane > 0 && m.logInPane():
		for _, s := range m.renderViewer(m.width, l.pane) {
			b.WriteString(s + "\n")
		}
	case l.pane > 0 && m.claudeOpen:
		if c := m.renderClaude(&b, l.pane); c != nil {
			cur = c
		}
	case l.pane > 0:
		m.renderPane(&b, l.pane)
	}
	b.WriteString(fit(m.statusText(), m.width) + "\n")
	b.WriteString(fit(m.hints(), m.width))
	lines := m.drawArmed(strings.Split(b.String(), "\n"))
	// Popups are placed when the first of them opens, and stay where they
	// are while any is open (ADR-127).
	switch {
	case !m.popupOpen():
		m.popTop = 0
	case m.popTop == 0:
		m.popTop = m.placePopup()
	}
	if m.logv != nil && !m.logInPane() {
		// Over the list's right side, from under the header to above the
		// status line; what is under it is not dimmed, as it is no popup.
		w, _ := m.logWidth()
		for i, s := range m.renderViewer(w, len(lines)-3) {
			lines[1+i] = place(lines[1+i], s, m.width-w)
		}
	}
	switch p, open := m.openPopup(); {
	case open && p.draw != nil:
		// The popup open, from its declaration, over the screen dimmed,
		// from the row popups are drawn from. Only one is drawn: the
		// confirm popup of what was written takes its place (ADR-121).
		top := m.popupTop()
		popup, at := p.draw()
		m.popupAt = boxAt(popup, top, m.width)
		lines = m.overlay(lines, popup, top, m.width)
		cur = nil
		if t := p.text; t != nil && t.focused && t.cursor != nil && at >= 0 {
			cur = inPopup(t.cursor(), popup, top+at, m.width)
		}
		if p.toast {
			lines = m.drawToast(lines)
		}
	case m.toast != nil:
		lines = m.drawToast(lines)
	}
	if len(lines) > m.height {
		lines = lines[:m.height]
	}
	if cur != nil && cur.Y >= len(lines) {
		cur = nil
	}
	return strings.Join(lines, "\n"), cur
}

// inPopup moves the cursor of an input drawn in a box from row at of the
// screen, inside the box's left edge, to where it is on the screen.
func inPopup(c *tea.Cursor, popup []string, at, width int) *tea.Cursor {
	if c == nil || len(popup) == 0 {
		return nil
	}
	c.X += max((width-lipgloss.Width(popup[0]))/2, 0) + lipgloss.Width("│ ")
	c.Y += at
	return c
}

// overlay puts a popup over the screen's lines, the screen dimmed under
// it: drawn in one faint color of the theme, so only the popup keeps its
// colors and stands out, as a dialog over a darkened page does.
func (m *Model) overlay(lines, popup []string, top, width int) []string {
	under := make([]string, len(lines))
	for i, l := range lines {
		under[i] = m.st.dim.Render(ansi.Strip(l))
	}
	return overlay(under, popup, top, width)
}

// overlay puts popup over lines from row top, in the middle, keeping what
// is left and right of it.
func overlay(lines, popup []string, top, width int) []string {
	out := append([]string(nil), lines...)
	left := 0
	if len(popup) > 0 {
		left = max((width-lipgloss.Width(popup[0]))/2, 0)
	}
	for i, p := range popup {
		if top+i < len(out) {
			out[top+i] = place(out[top+i], p, left)
		}
	}
	return out
}

// place draws over on top of base from cell x, keeping what is left and
// right of it. A wide character cut by an edge of over leaves a gap.
func place(base, over string, x int) string {
	left := ansi.Truncate(base, x, "")
	left += spaces(x - ansi.StringWidth(left))
	end := x + ansi.StringWidth(over)
	right := ansi.TruncateLeft(base, end, "")
	// A wide character across over's right edge comes back whole, which
	// would push the rest of the line a cell right; drop it.
	if ansi.StringWidth(right) > ansi.StringWidth(base)-end {
		right = ansi.TruncateLeft(base, end+1, "")
	}
	right = spaces(ansi.StringWidth(base)-end-ansi.StringWidth(right)) + right
	return left + "\x1b[m" + over + "\x1b[m" + right
}

// narrowWidth is the width under which the screen takes its narrow form,
// as on a phone held upright: the header shows only the tab shown, and a
// pull request's row takes two lines.
const narrowWidth = 80

// narrow reports whether the screen takes its narrow form.
func (m *Model) narrow() bool { return m.width < narrowWidth }

// narrowScopeWidth is the most cells the narrow header gives the scope's
// value; a longer one is cut.
const narrowScopeWidth = 12

// cells are the cells a part of a line takes: from x, w wide. w is 0 when
// the part is not drawn.
type cells struct{ x, w int }

// has reports whether x is in s.
func (s cells) has(x int) bool { return s.w > 0 && x >= s.x && x < s.x+s.w }

// headerPlan is the header as it is drawn, with where each part a click
// acts on is. It is worked out once, by header, for both the drawing and
// the clicks, so that they agree.
type headerPlan struct {
	line string
	// viewer is the viewer's name, which opens its page; scope the scope
	// switch's mark before, its name and its mark after.
	viewer cells
	scope  [3]cells
	// tabs are the tabs shown, the first of them tab from; prev and next
	// the marks either side of the tab in the narrow header.
	from       int
	tabs       []cells
	prev, next cells
	// events is the count of the events not seen, on line eventsY.
	events  cells
	eventsY int
	// more is the narrow header's second line, which holds headerParts.
	more string
}

// header lays the header out: the app, the viewer or the scope switch,
// and the tabs at its left, and headerParts at its right.
func (m *Model) header() headerPlan {
	if m.narrow() {
		return m.narrowHeader()
	}
	var h headerPlan
	at := lipgloss.Width(m.st.app.Render("desk") + m.st.dim.Render(" // "))
	if m.set.Scope != "" {
		w := m.scopeNameWidth()
		h.scope = [3]cells{{at, 1}, {at + 2, w}, {at + 3 + w, 1}}
	} else if name := m.viewerName(); name != "" {
		h.viewer = cells{at, lipgloss.Width(name)}
	}
	lead := m.headerLead()
	from, to := m.shownTabs()
	h.from = from
	at = lipgloss.Width(lead) + lipgloss.Width(tabsBefore(from))
	var tabs []string
	for i := from; i < to; i++ {
		l := m.tabLabel(i)
		tabs = append(tabs, l)
		h.tabs = append(h.tabs, cells{at, lipgloss.Width(l)})
		at += lipgloss.Width(l) + len(tabGap)
	}
	left := lead + m.st.dim.Render(tabsBefore(from)) + strings.Join(tabs, tabGap) + m.st.dim.Render(tabsAfter(to, len(m.tabs)))
	parts := m.headerParts()
	right := strings.Join(parts, headerSep)
	rw := lipgloss.Width(right)
	gap := m.width - lipgloss.Width(left) - rw - 1
	h.line = m.st.header.Render(fit(left+spaces(gap)+m.st.sub0.Render(right), m.width))
	// The right part is cut when it has no room, the cell after it first.
	if lipgloss.Width(left)+rw+1 <= m.width {
		at = m.width - 1 - rw
		for _, s := range parts {
			if strings.HasPrefix(ansi.Strip(s), "✦") {
				h.events = cells{at, lipgloss.Width(s)}
				break
			}
			at += lipgloss.Width(s) + lipgloss.Width(headerSep)
		}
	}
	return h
}

// shownTabs are the tabs the header has room for, from (included) to
// (left out), the shown one among them. The tabs shown move only when the
// shown one would be out of them, and take what room is left.
func (m *Model) shownTabs() (from, to int) {
	n := len(m.tabs)
	ws := make([]int, n)
	for i := range n {
		ws[i] = lipgloss.Width(m.tabLabel(i))
	}
	room := m.width - lipgloss.Width(m.headerLead()) - lipgloss.Width(m.headerRight()) - 1
	width := func(from, to int) int {
		w := lipgloss.Width(tabsBefore(from)) + lipgloss.Width(tabsAfter(to, n)) + len(tabGap)*(to-from-1)
		for _, x := range ws[from:to] {
			w += x
		}
		return w
	}
	from = min(m.tabFrom, m.cur)
	for from < m.cur && width(from, m.cur+1) > room {
		from++
	}
	to = m.cur + 1
	for to < n && width(from, to+1) <= room {
		to++
	}
	for from > 0 && width(from-1, to) <= room {
		from--
	}
	return from, to
}

// narrowHeader lays the header out on a narrow screen. Its first line has
// the tab shown in the middle, between the marks that go to the tab before
// and after it, the viewer or the scope's value at its left, cut to what
// is left of the middle, and which of the tabs it is at its right. Its
// second line has headerParts at its right, and is there even with none,
// so that the list does not move as they come and go.
func (m *Model) narrowHeader() headerPlan {
	st := m.st
	h := headerPlan{from: m.cur, eventsY: 1}
	label := m.tabLabel(m.cur)
	lw := lipgloss.Width(label)
	at := max((m.width-lw-4)/2, 0)
	h.prev, h.tabs, h.next = cells{at, 1}, []cells{{at + 2, lw}}, cells{at + 3 + lw, 1}
	// Two cells apart from the tab.
	room := at - 2
	var left string
	switch name := m.viewerName(); {
	case m.set.Scope != "":
		if w := min(m.scopeNameWidth(), narrowScopeWidth, room-2); w > 0 {
			v := st.sub0.Render(fit(allScope, w))
			if m.scope != "" {
				v = st.blue.Bold(true).Render(fit(safeLine(m.scope), w))
			}
			left = st.dim.Render("▾ ") + v
			h.scope[1] = cells{0, 2 + w}
		}
	case name != "" && room > 0:
		name = ansi.Truncate(name, room, "…")
		left = st.muted.Render(name)
		h.viewer = cells{0, lipgloss.Width(name)}
	}
	line := left + spaces(at-lipgloss.Width(left)) + st.blue.Render("‹") + " " + label + " " + st.blue.Render("›")
	pos := fmt.Sprintf("%d/%d", m.cur+1, len(m.tabs))
	if gap := m.width - 1 - lipgloss.Width(line) - lipgloss.Width(pos); gap >= 2 {
		line += spaces(gap) + st.dim.Render(pos)
	}
	// On the header's background to the end of the line, under what is
	// drawn in color too, so that its edge is straight.
	h.line = onBackground(line, st.header, m.width)

	parts := m.headerParts()
	right := strings.Join(parts, headerSep)
	rw := lipgloss.Width(right)
	gap := m.width - 1 - rw
	h.more = onBackground(spaces(max(gap, 0))+st.sub0.Render(right), st.header, m.width)
	// Cut at the right when they do not fit: the events take what is left
	// of them in sight.
	at = max(gap, 0)
	for _, s := range parts {
		if strings.HasPrefix(ansi.Strip(s), "✦") {
			if w := min(lipgloss.Width(s), m.width-1-at); w > 0 {
				h.events = cells{at, w}
			}
			break
		}
		at += lipgloss.Width(s) + lipgloss.Width(headerSep)
	}
	return h
}

// paneEdge is the top edge of a pane w wide, drawn in frame: left at its
// left, and the parts of right, joined by " · ", at its right. On a narrow
// screen the parts of right go, the last first, and then left is cut, so
// that the edge is never wider than the screen: a line wider than the
// terminal wraps and moves every line under it.
func (m *Model) paneEdge(frame lipgloss.Style, left string, right []string, w int) string {
	lw := lipgloss.Width(left)
	if room := max(w-5, 0); lw > room {
		left, lw = ansi.Truncate(left, room, "…"), room
	}
	head := frame.Render("╭ ") + left + " "
	tail := frame.Render(" ╮")
	if n := paneEdgeParts(lw, right, w); n > 0 {
		tail = " " + m.st.dim.Render(strings.Join(right[:n], " · ")) + tail
	}
	fill := w - lipgloss.Width(head) - lipgloss.Width(tail)
	return head + frame.Render(strings.Repeat("─", max(fill, 0))) + tail
}

// paneEdgeParts is how many of right's parts paneEdge keeps, from the first:
// as many as fit beside a left that is left cells wide.
func paneEdgeParts(left int, right []string, w int) int {
	for n := len(right); n > 0; n-- {
		// "╭ ", left and a space; a space, the parts and " ╮".
		if 2+left+1+1+lipgloss.Width(strings.Join(right[:n], " · "))+2 <= w {
			return n
		}
	}
	return 0
}

// tabGap is what comes between two tabs: the header's, the pane's and
// the diff's file tabs. The pills' own padding spaces them
// out.
const tabGap = " "

// pill is a tab named s, drawn on if it is the one shown and off if not,
// padded by a space on each side either way.
func pill(on, off lipgloss.Style, s string, shown bool) string {
	if shown {
		return on.Render(" " + s + " ")
	}
	return off.Render(" " + s + " ")
}

// tabsBefore and tabsAfter mark the tabs the header leaves out.
func tabsBefore(from int) string {
	if from > 0 {
		return "… "
	}
	return ""
}

func tabsAfter(to, n int) string {
	if to < n {
		return " …"
	}
	return ""
}

// headerLead is what the header shows before the tabs: the viewer, or with
// a scope set, the scope switch in its place (scopeSwitch).
func (m *Model) headerLead() string {
	if m.set.Scope != "" {
		return m.st.app.Render("desk") + m.st.dim.Render(" // ") + m.scopeSwitch() + "   "
	}
	return m.st.app.Render("desk") + m.st.dim.Render(" // ") + m.st.muted.Render(m.viewerName()) + "   "
}

// maxScopeWidth is the most cells the scope switch gives a value; a longer
// one is cut.
const maxScopeWidth = 24

// scopeSwitch is the value chosen between the marks that step to the one
// before and after it: as wide as the longest value, so that the tabs do
// not move as it changes, and in the active color while one is chosen.
func (m *Model) scopeSwitch() string {
	st := m.st
	w := m.scopeNameWidth()
	name := st.sub0.Render(fit(allScope, w))
	if m.scope != "" {
		name = st.blue.Bold(true).Render(fit(safeLine(m.scope), w))
	}
	return st.dim.Render("‹") + " " + name + " " + st.dim.Render("›")
}

// scopeNameWidth is the cells the scope switch gives the value's name.
func (m *Model) scopeNameWidth() int {
	w := lipgloss.Width(allScope)
	for _, v := range m.scopeChoices() {
		w = max(w, lipgloss.Width(safeLine(v)))
	}
	return min(w, maxScopeWidth)
}

// viewerName is the viewer as the header shows it, which a click opens.
func (m *Model) viewerName() string {
	if m.viewer == "" {
		return ""
	}
	return "@" + m.viewer
}

// tabLabel is tab i as the header shows it.
// searchCount is how many pull requests a search tab found, GitHub's
// count, less those it leaves out while it does not show them, as the
// inbox's unread count leaves out what it excludes (D31).
func (m *Model) searchCount(t *tab) int {
	if t.showExcluded {
		return t.total
	}
	return max(t.total-m.excludedOf(t).n, 0)
}

func (m *Model) tabLabel(i int) string {
	t := m.tabs[i]
	// A count read is shown while the rest of the tab is read: the status
	// line tells how far the reading is (ADR-050).
	count := "…"
	narrowed := false
	switch {
	case errors.Is(t.err, errNotRead):
		count = "-"
	case t.loaded && (t.inbox || t.err == nil) && m.narrowed(t):
		count, narrowed = fmt.Sprint(m.narrowedCount(t)), true
	case t.loaded && (t.inbox || t.err == nil) && m.scoped():
		// A scope is no narrowing typed: its count is the tab's, of the
		// value chosen, counted as the narrowed rows are.
		count = fmt.Sprint(m.narrowedCount(t))
	case t.inbox && t.loaded:
		count = fmt.Sprint(m.unreadShown(t))
	case t.loaded && t.err == nil:
		count = fmt.Sprint(m.searchCount(t))
	case t.err != nil:
		count = "!"
	}
	// The key is fainter than the name, and so is the count in parentheses
	// except on the tab shown, so neither reads as part of the name. The
	// key is inside the tab's pill, so that it reads as this tab's. Every
	// tab is padded as the pill of the one shown is, so that none moves
	// when it changes.
	st := m.st
	key := ""
	if ks := m.keys.Keys(keymap.Action(fmt.Sprintf("tab_%d", i+1))); len(ks) > 0 {
		key = " " + ks[0]
	}
	// A count of rows narrowed is in the filter line's yellow, so that it
	// reads as the filter's and not as the tab's whole.
	if i == m.cur {
		c := st.tabOn.Render("(" + count + ")")
		if narrowed {
			c = st.tabOn.Foreground(st.p.yellow).Render("(" + count + ")")
		}
		return st.tabKeyOn.Render(key) + st.tabOn.Render(" "+t.name+" ") + c + st.tabOn.Render(" ")
	}
	c := st.dim.Render("(" + count + ")")
	if narrowed {
		c = st.yellow.Render("(" + count + ")")
	}
	return st.dim.Render(key) + st.tabOff.Render(" "+t.name+" ") + c + " "
}

func (m *Model) headerRight() string {
	return m.st.sub0.Render(strings.Join(m.headerParts(), headerSep))
}

// headerSep is what sets the parts of the header's right apart.
const headerSep = " · "

// headerParts are the parts of the header's right.
func (m *Model) headerParts() []string {
	t, st := m.tab(), m.st
	var parts []string
	// The rows are from the cache, or a reading again failed.
	if !t.asOf.IsZero() {
		parts = append(parts, st.yellow.Render("as of "+t.asOf.Local().Format("15:04")))
	}
	if n := m.unseen(); n > 0 {
		parts = append(parts, st.mauve.Render(fmt.Sprintf("✦%d", n))+" "+st.dim.Render(m.firstKey("events")))
	}
	if s := m.tally(); s != "" {
		parts = append(parts, s)
	}
	if n := len(m.selected); n > 0 {
		parts = append(parts, st.mauve.Render(fmt.Sprintf("%d selected", n)))
	}
	// Results on the rows take the place of the tab's counts.
	if len(m.progress) > 0 {
		return parts
	}
	if t.loaded && t.total > len(t.prs) && !t.inbox {
		parts = append(parts, fmt.Sprintf("showing %d of %d", len(t.prs), t.total))
	}
	if len(t.warnings) > 0 {
		parts = append(parts, st.yellow.Render("⚠ read in part"))
	}
	return parts
}

// toldInPlace are the actions whose key is told where it works, in the
// status line or at the foot of a popup, and not in the hints or the ? list.
// Every other action is listed.
var toldInPlace = map[keymap.Action]bool{
	"retry": true, "chat_restart": true, "release_notes": true,
}

// openPopup is the popup that takes the keys, as the shared popup layer
// reads it, in the order Model.key looks for one; ok is false with none.
func (m *Model) openPopup() (popupSpec, bool) {
	switch {
	case m.bulk != nil:
		return m.bulkSpec(), true
	case m.notesAt != nil:
		return m.notesSpec(), true
	case m.picker != nil:
		return m.pickSpec(), true
	case m.chooser != nil:
		return m.chooserSpec(), true
	case m.tabList != nil:
		return m.tabListSpec(), true
	case m.menu != nil:
		return m.menuSpec(), true
	case m.triage != nil && m.triage.open:
		return m.triageSpec(), true
	case m.help && m.relBox != nil:
		return m.releaseSpec(), true
	case m.help:
		return m.helpSpec(), true
	case m.filtering:
		return popupSpec{}, false
	case m.compose != nil:
		return m.composeSpec(), true
	}
	return popupSpec{}, false
}

// drawToast puts the toast of a notification over the line above the
// status line, at its right, when there is one and room for it.
func (m *Model) drawToast(lines []string) []string {
	if m.toast == nil || len(lines) <= 3 {
		return lines
	}
	toast := m.st.border.Render("╭ ") + m.noteIcon(m.toast.icon) + " " + m.st.sub1.Render(m.toast.title) + " " +
		m.st.dim.Render("· "+m.firstKey("events")+" to see") + m.st.border.Render(" ╮")
	at := len(lines) - 3
	lines[at] = place(lines[at], toast, max(m.width-lipgloss.Width(toast)-1, 0))
	return lines
}

// popupBoxHeight is how many lines the box of the popup open takes, drawn
// as it would be now.
func (m *Model) popupBoxHeight() int {
	p, ok := m.openPopup()
	if !ok || p.draw == nil {
		return 0
	}
	lines, _ := p.draw()
	return len(lines)
}

// popupOpen reports whether a popup takes the keys.
func (m *Model) popupOpen() bool { _, ok := m.openPopup(); return ok }

// keyHint is a part of the key line: what it shows, and the key a tap on
// it presses, "" for one that presses none.
type keyHint struct{ text, key string }

// hints is the key line drawn.
func (m *Model) hints() string {
	var parts []string
	for _, h := range m.keyLine() {
		parts = append(parts, h.text)
	}
	return strings.Join(parts, m.st.dim.Render(" · "))
}

// keyLine is the key line of what has the focus. It holds the ways in (the
// menu of enter, and ? for every key) and the keys nothing else on the
// screen tells: the menu shows what can be done to a pull request, the
// preview pane its own keys, and the header the key of the events.
func (m *Model) keyLine() []keyHint {
	var as []keymap.Action
	// esc is told where it steps back; on the list it clears a selection or
	// a filter, and is not told when it would quit.
	back := "back"
	recall := ""
	switch {
	case m.triage != nil && m.triage.open && m.triage.typing && len(m.askMenu()) > 0:
		// Levels over the triage's text box that read their own keys, and
		// tell them in the popup's frame (ADR-126).
		back = "close"
	case m.triage != nil && m.triage.open && m.triage.typing && m.triage.search != nil:
		back = "cancel"
	case m.popupOpen():
		// A popup tells its keys in its frame; the key line holds only its
		// most important ones (ADR-125).
		p, _ := m.openPopup()
		return m.popupKeyLine(p)
	case m.filtering:
		as = []keymap.Action{"accept"}
		if m.canComplete() {
			as = append(as, "complete")
		}
	case m.typingChat():
		as = []keymap.Action{"accept"}
		if c := m.chat(); nextSuggestion(suggestions(c), c.input.Value()) != "" || askGhost(&c.input, &c.recall, suggestions(c), chatHistory(c)) != "" {
			as = append(as, "complete")
		}
		if len(chatHistory(m.chat())) > 0 {
			as = append(as, "history_search")
		}
		as = append(as, "draft_review", "open_claude")
		recall = m.recallHint(&m.chat().recall, chatHistory(m.chat()))
		if m.chat().search != nil {
			as, recall, back = []keymap.Action{"accept", "history_search"}, "", "cancel"
		}
	case m.logv != nil:
		as = []keymap.Action{"log_this_pr", "bottom", "log", "help"}
		back = "close"
	case m.fullPane():
		as = []keymap.Action{"preview_tab", "menu", "help"}
	case m.claudeShown():
		// While Claude answers: esc stops it, and chat_close goes back.
		// One answering in another gh-desk is not stopped here, and
		// esc goes back.
		as = []keymap.Action{"chat_close", "help"}
		back = ""
		if c := m.chat(); c.cancel != nil && !c.stopping {
			back = "stop"
		}
	case len(m.selected) > 0:
		as = []keymap.Action{"menu", "select", "select_shown", "clear_selection", "help"}
		back = "clear"
	default:
		as = []keymap.Action{"menu", "select", "select_rule", "triage", "log"}
		if m.retry != nil {
			as = append([]keymap.Action{"retry"}, as...)
		}
		if len(m.lastSelected) > 0 {
			as = append([]keymap.Action{"clear_selection"}, as...)
		}
		if m.tab().inbox {
			as = append(as, "hide")
		}
		// a is told where it has something to show or hide.
		if t := m.tab(); t.showExcluded || m.excludedOf(t).n > 0 {
			as = append(as, "show_excluded")
		}
		as = append(as, "filter", "help")
		back = ""
		if m.filter != "" || m.tab().ruleFilter != nil {
			back = "clear"
		}
	}
	// The keys of ? and esc are kept: the hints that do not fit go from
	// before them, the last first, since ? tells every key.
	var head, tail []keyHint
	for _, a := range as {
		ks := m.keys.Keys(a)
		if len(ks) == 0 {
			continue
		}
		part := keyHint{m.st.key.Render(ks[0]) + " " + m.st.muted.Render(m.keys.Help(a)), ks[0]}
		if a == "help" {
			tail = append(tail, part)
		} else {
			head = append(head, part)
		}
	}
	if recall != "" {
		head = slices.Insert(head, min(1, len(head)), keyHint{text: recall})
	}
	if back != "" {
		tail = append(tail, keyHint{m.st.key.Render(keymap.Back) + " " + m.st.muted.Render(back), keymap.Back})
	}
	width := func() int {
		w := 0
		for i, h := range append(slices.Clone(head), tail...) {
			if i > 0 {
				w += 3
			}
			w += ansi.StringWidth(h.text)
		}
		return w
	}
	for len(head) > 0 && width() > m.width {
		head = head[:len(head)-1]
	}
	return append(head, tail...)
}

// keyHintAt is the part of the key line at x, as hints draws it.
func (m *Model) keyHintAt(x int) (keyHint, bool) {
	at := 0
	for i, h := range m.keyLine() {
		if i > 0 {
			at += 3
		}
		w := ansi.StringWidth(h.text)
		if x >= at && x < at+w {
			return h, true
		}
		at += w
	}
	return keyHint{}, false
}

// filterLine reports whether the line under the header shows a filter: the
// one typed, or the rules the tab's rows are narrowed to.
func (m *Model) filterLine() bool {
	return m.filtering || m.filter != "" || m.tab().ruleFilter != nil
}

// renderFilter is the line of the filters: the text typed, and the rules
// the tab is narrowed to with how many rows they leave.
func (m *Model) renderFilter() string {
	st, t := m.st, m.tab()
	var parts []string
	if m.filtering || m.filter != "" {
		// No cursor is drawn: render gives the terminal's to the end of it.
		s := st.yellow.Render("/ ") + renderFilterText(m.filter, st.yellow, st.blue)
		// While it is typed, what the filter may ask follows the cursor,
		// faint.
		if m.filtering {
			s += st.dim.Render(m.filterGhost())
		}
		parts = append(parts, s)
	}
	if t.ruleFilter != nil {
		n := 0
		for _, r := range m.rowsOf(t, m.filter, t.ruleFilter, nil) {
			if r.kind == rowPR {
				n++
			}
		}
		rule := st.yellow.Render("rule: "+ruleNames(t.ruleFilter)) + st.dim.Render(fmt.Sprintf(" · %d PRs", n))
		if t.readingBodies {
			rule += " " + m.working(st.dim, "reading descriptions…")
		}
		parts = append(parts, rule)
	}
	return strings.Join(parts, st.dim.Render("   "))
}
