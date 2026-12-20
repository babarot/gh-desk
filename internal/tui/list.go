package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/babarot/gh-desk/internal/model"
	"github.com/babarot/gh-desk/internal/plan"
	"github.com/babarot/gh-desk/internal/runner"
	"github.com/babarot/gh-desk/internal/tui/keymap"
)

// selection is who selected a pull request: the user, or Claude in a plan
// the user applied.
type selection int

const (
	byHand selection = iota + 1
	byClaude
)

func (m *Model) isSelected(k model.PRKey) bool {
	_, ok := m.selected[k]
	return ok
}

// listKey handles a key on the list.
func (m *Model) listKey(k string) tea.Cmd {
	t := m.tab()
	rs := m.rows(t)
	is := func(a keymap.Action) bool { return m.keys.Matches(a, k) }
	move := m.moveTo
	switch {
	case is("quit"):
		return tea.Quit
	case k == keymap.Back:
		switch {
		case m.pane.full:
			// The whole-screen preview is a level over the list: esc
			// steps out of it first.
			m.pane.full = false
			return m.ensure()
		case len(m.selected) > 0:
			m.clearSelection()
		case m.filter != "" || t.ruleFilter != nil:
			m.filter, t.ruleFilter = "", nil
		default:
			m.say(m.nothingToClear())
		}
		return nil
	case is("down"):
		return move(t.sel + 1)
	case is("up"):
		return move(t.sel - 1)
	case is("page_down"):
		return move(t.sel + m.listHeight())
	case is("page_up"):
		return move(t.sel - m.listHeight())
	case is("top"):
		return move(0)
	case is("bottom"):
		return move(len(rs) - 1)
	case is("next_tab"):
		return m.switchTab(m.cur + 1)
	case is("prev_tab"):
		return m.switchTab(m.cur - 1)
	case tabKey(is) >= 0:
		if i := tabKey(is); i < len(m.tabs) {
			return m.switchTab(i)
		}
	case is("filter"):
		m.filtering = true
	case is("refresh"):
		return tea.Batch(m.refresh(), m.takeLock())
	case is("events"):
		m.openNotes()
		return nil
	case is("select_shown"):
		for _, r := range rs {
			if r.kind == rowPR && !m.isSelected(r.pr.Key) {
				m.selected[r.pr.Key] = byHand
			}
		}
		return nil
	case is("clear_selection"):
		if len(m.selected) > 0 {
			m.clearSelection()
		} else {
			m.restoreSelection()
		}
		return nil
	case is("retry"):
		return m.tryAgain()
	case is("select_rule"):
		return m.openPick()
	case is("next_scope"):
		return m.stepScope(1)
	case is("prev_scope"):
		return m.stepScope(-1)
	case is("choose_scope"):
		return m.openChooser()
	case is("triage"):
		return m.openTriage()
	case is("approve") && len(m.selected) > 0:
		return m.startApprove()
	case is("merge"):
		return m.startBulk(runner.Merge)
	case is("stop"):
		return m.stopWork()
	case is("draft"):
		return m.startDraft()
	case is("close"):
		return m.startClose()
	case is("comment"):
		return m.startComment()
	case is("review") && len(m.selected) > 0:
		return m.startReview()
	case is("ask_claude") && len(m.selected) > 0:
		m.refuse("ask claude: one pull request at a time")
		return nil
	case is("hide") && len(m.selected) > 0:
		return m.hideSelected()
	case is("browse") && len(m.selected) > 0:
		return m.browseAll(m.menuTargets())
	case is("copy_url"):
		return m.copyURLs(m.menuTargets())
	case is("show_excluded"):
		t.showExcluded = !t.showExcluded
	case is("log"):
		return m.openLog()
	case is("preview"):
		m.pane.on = !m.pane.on
		return m.ensure()
	case is("preview_full"):
		m.pane.full = !m.pane.full
		return m.ensure()
	case is("preview_grow"):
		return m.resizePane(m.pane.height + 1)
	case is("preview_shrink"):
		return m.resizePane(m.pane.height - 1)
	case is("preview_tab"):
		m.pane.toggleMode()
		return m.ensure()
	case is("preview_down"):
		m.pane.scroll += 3
	case is("preview_up"):
		m.pane.scroll = max(0, m.pane.scroll-3)
	case is("next_file"):
		m.jumpFile(1)
	case is("prev_file"):
		m.jumpFile(-1)
	case is("fold"):
		m.foldPart()
	}
	r, ok := m.current()
	if !ok {
		return nil
	}
	if is("menu") {
		return m.openRow(r)
	}
	if r.kind == rowGroup {
		switch {
		case is("expand"):
			t.setFolded(r.section, false)
		case is("collapse"):
			t.setFolded(r.section, true)
		case is("select"):
			// A section's head selects every pull request in it, or clears
			// them when all are selected.
			// The rows, not t.prs: the inbox's are its notifications.
			var in []model.PRKey
			for _, o := range m.rowsOf(t, m.filter, t.ruleFilter, nil) {
				if o.kind == rowPR && o.ex.at == r.section && !slices.Contains(in, o.pr.Key) {
					in = append(in, o.pr.Key)
				}
			}
			all := len(in) > 0
			for _, k := range in {
				all = all && m.isSelected(k)
			}
			for _, k := range in {
				switch {
				case all:
					delete(m.selected, k)
				case !m.isSelected(k):
					m.selected[k] = byHand
				}
			}
		}
		return nil
	}
	p := r.pr
	switch {
	case is("select"):
		if m.isSelected(p.Key) {
			delete(m.selected, p.Key)
		} else {
			m.selected[p.Key] = byHand
		}
		return move(t.sel + 1)
	case is("approve"):
		return m.startApprove()
	case is("review"):
		return m.startReview()
	case is("ask_claude"):
		return m.openChat(p)
	case is("browse"):
		return m.browse(p)
	case is("hide"):
		return m.hide(p, r.notif)
	case is("expand"):
		return m.stepPane(p, 1)
	case is("collapse"):
		return m.stepPane(p, -1)
	}
	return nil
}

// moveTo puts the cursor on row to of the tab shown.
func (m *Model) moveTo(to int) tea.Cmd {
	t := m.tab()
	rs := m.rows(t)
	if len(rs) == 0 {
		return nil
	}
	to = min(max(to, 0), len(rs)-1)
	if to != t.sel {
		t.sel = to
		m.pane.scroll = 0
	}
	return m.ensure()
}

// openRow opens the action menu of a pull request, or folds or unfolds a
// section.
func (m *Model) openRow(r row) tea.Cmd {
	if r.kind == rowGroup {
		t := m.tab()
		t.setFolded(r.section, !t.foldedAt(r.section))
		return nil
	}
	return m.openMenu()
}

func (m *Model) switchTab(i int) tea.Cmd {
	m.cur = (i + len(m.tabs)) % len(m.tabs)
	// What changed in the tab while it was not shown changed unseen.
	m.settle(m.tab(), true)
	m.tabFrom, _ = m.shownTabs()
	m.pane.scroll = 0
	// A tab not read for longer than the refresh interval is read again
	// when it is opened.
	if at, ok := m.refreshed[m.cur]; ok && m.set.Refresh > 0 && m.set.Now().Sub(at) > m.set.Refresh && !m.tab().loading {
		return tea.Batch(m.ensure(), m.loadTab(m.cur))
	}
	return m.ensure()
}

func (m *Model) filterKey(msg tea.KeyPressMsg) tea.Cmd {
	k := msg.String()
	if !m.keys.Matches("complete", k) {
		m.cycle = filterCycle{}
	}
	switch {
	case k == keymap.Back:
		m.filtering, m.filter = false, ""
	case m.keys.Matches("accept", k):
		m.filtering = false
	case m.keys.Matches("complete", k):
		m.complete()
	case m.keys.Matches("erase", k):
		if r := []rune(m.filter); len(r) > 0 {
			m.filter = string(r[:len(r)-1])
		}
	case m.keys.Matches("erase_word", k):
		m.filter = eraseWord(m.filter)
	case msg.Text != "":
		m.filter += msg.Text
	}
	m.tab().sel, m.tab().offset = 0, 0
	return m.ensure()
}

// nothingToClear tells why esc did nothing at the top of the list, and
// how to quit instead.
func (m *Model) nothingToClear() string {
	quit := keymap.Interrupt
	if ks := m.keys.Keys("quit"); len(ks) > 0 {
		quit = ks[0]
	}
	return fmt.Sprintf("esc: nothing to clear; %s quits", quit)
}

// eraseWord drops the last word of s and the separators after it, as
// ctrl+w does in a shell. A word ends at a space, a slash or a colon, so
// "repo:owner/name" goes back to "repo:owner/", then "repo:".
func eraseWord(s string) string {
	s = strings.TrimRightFunc(s, isWordSeparator)
	i := strings.LastIndexFunc(s, isWordSeparator)
	if i < 0 {
		return ""
	}
	_, n := utf8.DecodeRuneInString(s[i:])
	return s[:i+n]
}

// isWordSeparator tells whether r ends a word for eraseWord.
func isWordSeparator(r rune) bool {
	return unicode.IsSpace(r) || r == '/' || r == ':'
}

// hide puts a pull request away: in a section it is hidden here only; in
// the inbox its notification is marked done on GitHub. It leaves the
// selection, so what is out of sight is not acted on.
func (m *Model) hide(p model.PR, n *model.Notification) tea.Cmd {
	cmd, done := m.putAway(p.Key, n)
	if done {
		m.say(fmt.Sprintf("marked done: %s", p.Key))
	} else {
		m.say(fmt.Sprintf("hidden here: %s (the request on GitHub stays)", p.Key))
	}
	return tea.Batch(m.ensure(), cmd)
}

// putAway hides k in the tab shown and takes it out of the selection; in
// the inbox, with its notification n, it also marks n done, and done says
// so. One that fails to be marked done can be tried again.
func (m *Model) putAway(k model.PRKey, n *model.Notification) (cmd tea.Cmd, done bool) {
	t := m.tab()
	t.hidden[k] = true
	delete(m.selected, k)
	if !t.inbox || n == nil {
		return nil, false
	}
	delete(m.unread, k)
	note := *n
	return m.markDone(note), true
}

// selectedHere are the selected pull requests the tab shown shows, each
// with its notification in the inbox: through the filter and the rules,
// and in the inbox not left out as settled. A folded group counts as
// shown, since its header is. What is selected and not shown is never put
// away unseen.
func (m *Model) selectedHere() ([]model.PRKey, []*model.Notification) {
	t := m.tab()
	var ks []model.PRKey
	var ns []*model.Notification
	for _, r := range m.rowsOf(t, m.filter, t.ruleFilter, nil) {
		if r.kind == rowPR && m.isSelected(r.pr.Key) && !slices.Contains(ks, r.pr.Key) {
			ks, ns = append(ks, r.pr.Key), append(ns, r.notif)
		}
	}
	return ks, ns
}

// hideSelected puts away the selected pull requests the tab shown shows,
// as hide does one; the others stay selected.
func (m *Model) hideSelected() tea.Cmd {
	ks, ns := m.selectedHere()
	if len(ks) == 0 {
		m.refuse("hide: none of the selection is shown here")
		return nil
	}
	cmds := []tea.Cmd{nil}
	for i, k := range ks {
		cmd, _ := m.putAway(k, ns[i])
		cmds = append(cmds, cmd)
	}
	what := fmt.Sprintf("hidden here: %d pull requests (the requests on GitHub stay)", len(ks))
	if m.tab().inbox {
		what = fmt.Sprintf("marked done: %d pull requests", len(ks))
	}
	if left := len(m.selected); left > 0 {
		what += fmt.Sprintf("; %d selected not shown here stay selected", left)
	}
	m.say(what)
	cmds[0] = m.ensure()
	return tea.Batch(cmds...)
}

// maxBrowse is the most pull requests the browser opens at once: V can
// select hundreds, and each is a tab of the browser. A constant, as no one
// wants that many tabs.
const maxBrowse = 10

// browseAll opens each of prs in the browser, or none past maxBrowse.
func (m *Model) browseAll(prs []model.PR) tea.Cmd {
	if len(prs) > maxBrowse {
		m.refuse(fmt.Sprintf("open at most %d in the browser: %d selected", maxBrowse, len(prs)))
		return nil
	}
	var cmds []tea.Cmd
	for _, p := range prs {
		cmds = append(cmds, m.browse(p))
	}
	return tea.Batch(cmds...)
}

// copyURLs copies the URLs of prs to the clipboard, a line each, in the
// order of the list. It goes through the terminal (OSC 52), so nothing is
// run. The selection stays: nothing was changed, so the next key can act on
// it too.
func (m *Model) copyURLs(prs []model.PR) tea.Cmd {
	var urls []string
	for _, p := range prs {
		if p.URL != "" {
			urls = append(urls, p.URL)
		}
	}
	switch len(urls) {
	case 0:
		return nil
	case 1:
		m.say("copied " + urls[0])
	default:
		m.say(fmt.Sprintf("copied %d URLs", len(urls)))
	}
	return tea.SetClipboard(strings.Join(urls, "\n"))
}

func (m *Model) browse(p model.PR) tea.Cmd { return m.browseURL(p.URL) }

// browseURL opens a page in the browser.
func (m *Model) browseURL(url string) tea.Cmd {
	if url == "" {
		return nil
	}
	return func() tea.Msg { return browseMsg{m.src.Browse(url)} }
}

// layout is how the screen's lines are shared out.
type layout struct {
	list, pane int
}

func (m *Model) layout() layout {
	if m.fullPane() {
		return layout{pane: m.height - 2 - m.fullTop()}
	}
	return m.listLayout()
}

// listLayout is the layout with the list shown, as it is under the
// whole-screen preview: what keeps the cursor in sight counts by it, so
// that leaving the preview finds the list as it was.
func (m *Model) listLayout() layout { return m.layoutFor(m.pane.on || m.logInPane()) }

// fullPane says the preview takes the whole screen under the header, in
// place of the list. The log viewer and Claude, which take the pane's
// place, keep it under the list; a screen too short for the pane's fewest
// lines keeps the list, as it would with the pane under it.
func (m *Model) fullPane() bool {
	return m.pane.full && !m.logInPane() && !m.claudeOpen && m.height-2-m.fullTop()-2 >= minPaneHeight
}

// fullTop is the line the whole-screen preview starts on: under the
// header, its narrow second line and the filter line, where the list's
// column header was.
func (m *Model) fullTop() int {
	if m.narrow() {
		return m.top() + 1
	}
	return m.top()
}

// layoutFor is the layout with the bottom pane shown or not; the log
// viewer takes its place when the screen is narrow, whether the preview
// is on or off.
func (m *Model) layoutFor(on bool) layout {
	// header, column header, status line, key line
	rest := m.height - 4
	if m.filterLine() {
		rest--
	}
	pane := 0
	if on && m.pane.height > 0 {
		pane = m.pane.height + 2
		// The list keeps at least listKeeps(rest); the pane shrinks
		// first, and goes when it would show fewer than six.
		if keep := listKeeps(rest); rest-pane < keep {
			pane = rest - keep
		}
		if pane-2 < 6 {
			pane = 0
		}
	}
	return layout{list: max(rest-pane, 1), pane: pane}
}

// listHeight is how many lines the rows of the tab shown take.
func (m *Model) listHeight() int { return m.rowLines(m.tab(), m.listLayout().list) }

// rowLines are the lines of a list of height lines that t's rows take:
// while the tab leaves some out, its last line says how many, whatever
// the rows are (D30). Those the filter and rules would hide are not
// counted.
func (m *Model) rowLines(t *tab, height int) int {
	if height > 1 && !t.showExcluded && m.excludedPassing(t, m.filter, t.ruleFilter).n > 0 {
		return height - 1
	}
	return height
}

// listPlan is the list under its column header as renderList draws it,
// worked out once, by listPlan, for both the drawing and the clicks.
type listPlan struct {
	// loading is set while the tab is read for the first time: the list
	// then shows only that.
	loading bool
	// note is the line before the rows, the tab's error or that it has
	// none; "" with neither.
	note string
	// lines are what each line under the note shows: a line of a row.
	lines []rowLine
	// excluded is set when the line under the rows says how many the tab
	// leaves out.
	excluded bool
}

// rowLine is line part of row row of the list.
type rowLine struct{ row, part int }

// rowHeight is how many lines row r takes in the list: one, whatever the
// width. listPlan counts lines, so that a form of a row taller than a line
// needs only this to say so.
func (m *Model) rowHeight(row) int { return 1 }

// listPlan lays out t's list in height lines under its column header. It
// keeps the cursor in the rows and scrolls the list, counting lines, so
// that the cursor's row is in sight whole.
func (m *Model) listPlan(t *tab, height int) listPlan {
	var p listPlan
	rs := m.rows(t)
	if len(rs) > 0 {
		t.sel = min(max(t.sel, 0), len(rs)-1)
	}
	if !t.loaded && t.loading {
		p.loading = true
		return p
	}
	room := m.rowLines(t, height)
	p.excluded = room < height
	switch {
	case t.err != nil:
		p.note = "  " + m.errText(t.err)
	case len(rs) == 0:
		p.note = m.st.muted.Render("  nothing here")
	}
	if p.note != "" {
		room--
	}
	lines := func(from, to int) int {
		n := 0
		for _, r := range rs[from:to] {
			n += m.rowHeight(r)
		}
		return n
	}
	if len(rs) == 0 {
		return p
	}
	if t.sel < t.offset {
		t.offset = t.sel
	}
	for t.offset < t.sel && lines(t.offset, t.sel+1) > room {
		t.offset++
	}
	for i := t.offset; i < len(rs); i++ {
		for part := range m.rowHeight(rs[i]) {
			if len(p.lines) >= room {
				return p
			}
			p.lines = append(p.lines, rowLine{i, part})
		}
	}
	return p
}

// column is a column of the list.
type column struct {
	id    string
	title string
	width int // 0 takes what is left
	right bool
}

// columnDefs are every column, in the default order.
var columnDefs = []column{
	{id: "pr", title: "PR", width: 24}, {id: "title", title: "TITLE"}, {id: "author", title: "AUTHOR", width: 14},
	{id: "ci", title: "CI", width: 2}, {id: "merge", title: "MERGE", width: 5}, {id: "review", title: "REVIEW", width: 7}, {id: "why", title: "WHY", width: 10},
	{id: "size", title: "SIZE", width: 11}, {id: "age", title: "AGE", width: 4, right: true},
}

// rowLead is how many cells every row starts with, before its columns: the
// cursor and the row's mark stay at the start of the line wherever the
// columns are.
const rowLead = 4

// dropFirst are the columns left out on a narrow terminal, first to last,
// while TITLE would be narrower than minTitle; PR and TITLE are never left
// out (ADR-017). The ones that tell the least go first: MERGE is empty on
// most rows, and WHY repeats the group a row is in. With all the columns on
// a grouped tab, minTitle keeps SIZE down to 127 columns. Under narrowWidth
// the list has no columns: a row is packed (ADR-134).
var dropFirst = []string{"size", "author", "merge", "why", "age", "review", "ci"}

const minTitle = 27

func (m *Model) columns(t *tab) []column {
	w := m.width
	ids := m.set.Columns
	if ids == nil {
		for _, c := range columnDefs {
			ids = append(ids, c.id)
		}
	}
	var cols []column
	for _, id := range ids {
		switch {
		case id == "author" && m.allMine(t):
		case id == "why" && !m.anyWhy(t):
		default:
			if i := slices.IndexFunc(columnDefs, func(c column) bool { return c.id == id }); i >= 0 {
				cols = append(cols, columnDefs[i])
			}
		}
	}
	// TITLE takes what the others leave.
	titleWidth := func() int {
		fixed := rowLead
		for _, c := range cols {
			fixed += c.width + 2
		}
		return w - fixed - 1
	}
	for _, id := range dropFirst {
		if titleWidth() >= minTitle {
			break
		}
		cols = slices.DeleteFunc(cols, func(c column) bool { return c.id == id })
	}
	tw := max(titleWidth(), 10)
	for i := range cols {
		if cols[i].id == "title" {
			cols[i].width = tw
		}
	}
	return cols
}

// allMine reports whether every pull request of t is the viewer's, so the
// author column says nothing.
// anyWhy reports whether a pull request of t has something to show in
// WHY: the reason of a notification in the inbox, or whom a review is
// asked of. A tab where none has leaves the column out.
func (m *Model) anyWhy(t *tab) bool {
	if t.inbox {
		return len(t.notifs) > 0
	}
	return slices.ContainsFunc(t.prs, func(p model.PR) bool { return searchWhy(p, m.viewer) != "" })
}

func (m *Model) allMine(t *tab) bool {
	if m.viewer == "" || t.inbox || len(t.prs) == 0 {
		return false
	}
	return !slices.ContainsFunc(t.prs, func(p model.PR) bool { return p.Author != m.viewer })
}

func (m *Model) renderList(b *strings.Builder, height int) {
	t := m.tab()
	cols := m.columns(t)
	var hdr []string
	for _, c := range cols {
		s := fit(c.title, c.width)
		if c.right {
			s = spaces(c.width-lipgloss.Width(c.title)) + c.title
		}
		hdr = append(hdr, m.st.colHeader.Render(s))
	}
	if !m.narrow() {
		b.WriteString(spaces(rowLead) + strings.Join(hdr, "  ") + "\n")
	}

	p := m.listPlan(t, height)
	lines := 0
	if p.loading {
		// No group heads yet: their counts are not known, and a 0 there
		// looks like the list stopped.
		b.WriteString("  " + m.st.muted.Render("reading "+t.name+"… GitHub's search takes a few seconds") + "\n")
		for lines = 1; lines < height; lines++ {
			b.WriteString("\n")
		}
		return
	}
	if p.note != "" {
		b.WriteString(p.note + "\n")
		lines++
	}
	rs := m.rows(t)
	drawn, at := []string(nil), -1
	var np *narrowParts
	for _, l := range p.lines {
		if l.row != at {
			r := rs[l.row]
			s := ""
			if m.narrow() && r.kind == rowPR {
				// Measured once for the rows drawn, which line up by it.
				if np == nil {
					v := m.narrowPartsOf(t)
					np = &v
				}
				s = m.narrowRow(r, *np, l.row == t.sel, l.row)
			} else {
				s = m.renderRow(r, cols, l.row == t.sel, l.row)
			}
			drawn, at = strings.Split(s, "\n"), l.row
		}
		b.WriteString(drawn[l.part] + "\n")
		lines++
	}
	if p.excluded {
		// The line under the rows, the last one when they fill the list,
		// says how many the tab leaves out.
		b.WriteString(m.st.dim.Render("  "+excludedLine(m.excludedPassing(t, m.filter, t.ruleFilter))+" · "+m.firstKey("show_excluded")+" to show") + "\n")
		lines++
	}
	for ; lines < height; lines++ {
		b.WriteString("\n")
	}
}

// answering reports whether Claude is answering here about the pull
// request k.
func (m *Model) answering(k model.PRKey) bool {
	c, ok := m.chats[k]
	return ok && c.Running()
}

// shownPR is the pull request k as a row of t would show it, when one
// would (shows). ok is false otherwise.
func (m *Model) shownPR(t *tab, k model.PRKey) (p model.PR, ok bool) {
	now := m.set.Now()
	for _, p := range t.prs {
		if p.Key != k {
			continue
		}
		if _, ok := m.shows(t, p, nil, m.filter, t.ruleFilter, now); ok {
			return p, true
		}
	}
	return model.PR{}, false
}

// excludedLine says how many c are excluded, and of them how many as
// merged or closed and how many unread.
func excludedLine(c excludedCount) string {
	noun := "pull requests"
	if c.n == 1 {
		noun = "pull request"
	}
	s := fmt.Sprintf("%d %s excluded", c.n, noun)
	var parts []string
	if c.settled > 0 {
		parts = append(parts, fmt.Sprintf("%d %s", c.settled, settledName))
	}
	if c.unread > 0 {
		parts = append(parts, fmt.Sprintf("%d unread", c.unread))
	}
	if len(parts) > 0 {
		s += " (" + strings.Join(parts, ", ") + ")"
	}
	return s
}

// claudeIn reports whether Claude is answering about a pull request in
// the section i of the tab shown, and whether an answer came in it unseen.
func (m *Model) claudeIn(i int) (answering, unseen bool) {
	t := m.tab()
	for k, c := range m.chats {
		if !c.Running() && !c.unseen {
			continue
		}
		if p, ok := m.shownPR(t, k); ok && m.sectionOf(t, p) == i {
			answering = answering || c.Running()
			unseen = unseen || !c.Running() && c.unseen
		}
	}
	return answering, unseen
}

// onScreen reports whether the pull request k is on the screen: its row
// in the part of the list renderList draws, or the head of its folded
// section there.
func (m *Model) onScreen(k model.PRKey) bool {
	t := m.tab()
	if !t.loaded && t.loading {
		return false
	}
	rs := m.rows(t)
	for _, l := range m.listPlan(t, m.listLayout().list).lines {
		switch r := rs[l.row]; {
		case r.kind == rowPR && r.pr.Key == k:
			return true
		case r.kind == rowGroup && t.foldedAt(r.section):
			if p, ok := m.shownPR(t, k); ok && m.sectionOf(t, p) == r.section {
				return true
			}
		}
	}
	return false
}

// renderRow is r drawn on line n of the list.
func (m *Model) renderRow(r row, cols []column, sel bool, n int) string {
	if r.kind == rowGroup {
		cursor := " "
		if sel {
			cursor = m.st.blue.Render("▎")
		}
		t := m.tab()
		arrow := "▾"
		if t.foldedAt(r.section) {
			arrow = "▸"
		}
		name := sectionName(t.sections[r.section])
		label := m.st.group.Render(name)
		var tail string
		if t.foldedAt(r.section) {
			// A folded section tells what its rows would.
			switch answering, unseen := m.claudeIn(r.section); {
			case answering:
				if m.set.Shimmer {
					label = m.shimmer(m.st.group, name)
				}
				tail = " " + m.st.mauve.Render(m.claudeFrame())
			case unseen:
				tail = " " + m.st.mauve.Render("✦")
			}
		}
		line := cursor + " " + arrow + " " + label + " " + m.st.dim.Render(fmt.Sprint(r.count)) + tail
		if sel {
			return onBackground(line, m.st.sel, m.width)
		}
		// Cut to the width, as a line that wraps moves every row under it.
		if lipgloss.Width(line) > m.width {
			return fit(line, m.width)
		}
		return line
	}
	var cells []string
	prog, running := m.progress[r.pr.Key]
	from, to, steal := progressOver(cols)
	for i := 0; i < len(cols); i++ {
		c := cols[i]
		if running && i == from {
			// The progress takes the cells from..to, and steal more from the
			// end of TITLE, so no column moves.
			w := steal
			for _, pc := range cols[from:to] {
				w += pc.width
			}
			w += 2 * max(to-from-1, 0)
			cells = append(cells, fit(m.progressText(prog), w))
			i = to - 1
			continue
		}
		width := c.width
		if running && c.id == "title" {
			width -= steal
		}
		var s string
		if c.id == "pr" {
			s = m.prCell(r, width)
		} else {
			s = m.cell(c.id, r, sel, n)
		}
		if (r.ex.excluded() || r.gone) && c.id != "pr" {
			// A row the exclusion leaves out, shown with a, or one kept for
			// the cursor, is drawn dim past its cursor and mark.
			s = m.st.dim.Render(ansi.Strip(s))
		}
		if c.right {
			s = spaces(width-lipgloss.Width(s)) + s
		}
		cells = append(cells, fit(s, width))
	}
	if running && from == len(cols) {
		// No column right of TITLE: the progress is all taken from it.
		cells = append(cells, fit(m.progressText(prog), steal-2))
	}
	line := m.rowStart(r, sel) + strings.Join(cells, "  ")
	if bg, ok := m.rowBackground(r.pr.Key, sel); ok {
		return onBackground(line, bg, m.width)
	}
	return line
}

// narrowRow is a pull request's row on a narrow screen, one line packed
// rather than in columns: its name and title, and at its right the parts
// of narrowParts.
func (m *Model) narrowRow(r row, np narrowParts, sel bool, n int) string {
	var line strings.Builder
	at := 0
	for _, f := range m.narrowFacts(r, np, sel, n) {
		line.WriteString(spaces(f.x-at) + f.text)
		at = f.x + lipgloss.Width(f.text)
	}
	s := m.rowStart(r, sel) + fit(line.String(), m.width-rowLead)
	if bg, ok := m.rowBackground(r.pr.Key, sel); ok {
		return onBackground(s, bg, m.width)
	}
	return s
}

// maxNarrowAuthor is the most cells a row on a narrow screen gives its
// author; a longer one is cut.
const maxNarrowAuthor = 7

// narrowParts are the widths of the parts at the right of the rows on a
// narrow screen, each the widest of the rows shown, so that they line up
// while the name and the title at the left are packed. none is set when
// there is no room for them; an author of 0 is left out.
type narrowParts struct {
	author, review, age int
	none                bool
}

// width is the cells the parts at the right take: the author and two
// cells, the checks and the reviews a cell apart, a cell, and the age.
func (np narrowParts) width() int {
	if np.none {
		return 0
	}
	w := 1 + 1 + np.review + 1 + np.age
	if np.author > 0 {
		w += np.author + 2
	}
	return w
}

// minNarrowLeft is the fewest cells the parts at the right leave the name
// and the title: with fewer, the author goes, and then the rest of them.
const minNarrowLeft = 8

// narrowPartsOf measures the parts at the right of t's rows.
func (m *Model) narrowPartsOf(t *tab) narrowParts {
	var np narrowParts
	for i, r := range m.rows(t) {
		if r.kind != rowPR {
			continue
		}
		np.author = max(np.author, min(lipgloss.Width(m.author(r.pr).text), maxNarrowAuthor))
		np.review = max(np.review, lipgloss.Width(m.cell("review", r, false, i)))
		np.age = max(np.age, lipgloss.Width(m.cell("age", r, false, i)))
	}
	w := m.width - 1 - rowLead
	if w-np.width() < minNarrowLeft {
		np.author = 0
	}
	if w-np.width() < minNarrowLeft {
		np.none = true
	}
	return np
}

// placedFact is a part of a row on a narrow screen, at x cells past the
// row's lead.
type placedFact struct {
	fact
	x int
}

// narrowFacts are the parts of a pull request's row on a narrow screen,
// from after its lead: its name, its title, and at the right its author,
// its checks and reviews, and its age; or, while an action is at work on
// it, how the action goes in their place. The name, the author and the
// checks have the page a click on them opens, as their columns do on a
// wide screen.
func (m *Model) narrowFacts(r row, np narrowParts, sel bool, n int) []placedFact {
	p, st := r.pr, m.st
	w := m.width - 1 - rowLead
	right := max(w-np.width(), 0)
	dim := r.ex.excluded() || r.gone
	faint := func(s string) string {
		if dim {
			return st.dim.Render(ansi.Strip(s))
		}
		return s
	}
	name := fmt.Sprintf("%s#%d", m.repoName(p), p.Key.Number)
	nw := min(lipgloss.Width(name), max(right-2, 0))
	var out []placedFact
	// prCell keeps the number whole; where even that does not fit, the
	// name is cut, so that nothing after it moves.
	if text := m.prCell(r, nw); nw > 0 {
		if lipgloss.Width(text) > nw {
			text = ansi.Truncate(text, nw, "…")
		}
		out = append(out, placedFact{fact{text: text, url: m.prURL(p)}, 0})
	}
	// The title stops two cells before the parts at the right.
	if tw := right - 2 - nw - 1; tw > 0 {
		out = append(out, placedFact{fact{text: faint(fit(m.cell("title", r, sel, n), tw))}, nw + 1})
	}
	if np.none {
		return out
	}
	if prog, ok := m.progress[p.Key]; ok {
		return append(out, placedFact{fact{text: fit(m.progressText(prog), np.width())}, right})
	}
	at := right
	if np.author > 0 {
		a := m.author(p)
		if lipgloss.Width(a.text) > np.author {
			a.text = ansi.Truncate(a.text, np.author, "…")
		}
		a.text = faint(a.text)
		out = append(out, placedFact{a, right})
		at += np.author + 2
	}
	checks := fact{text: faint(m.cell("ci", r, false, n))}
	if p.HeavyRead() && p.Checks != "" {
		checks.url = m.prURL(p) + "/checks"
	}
	out = append(out, placedFact{checks, at})
	out = append(out, placedFact{fact{text: faint(m.cell("review", r, false, n))}, at + 2})
	// The age at the right end, a cell after the longest.
	age := m.cell("age", r, false, n)
	out = append(out, placedFact{fact{text: faint(age)}, w - lipgloss.Width(age)})
	return out
}

// rowBackground is the background a pull request's row is drawn on;
// false when it has none.
func (m *Model) rowBackground(k model.PRKey, sel bool) (lipgloss.Style, bool) {
	switch by := m.selected[k]; {
	case sel && by == byHand:
		return m.st.pickedSel, true
	case by == byHand:
		return m.st.picked, true
	case sel && by == byClaude:
		return m.st.claudeSel, true
	case by == byClaude:
		return m.st.claude, true
	case sel:
		return m.st.sel, true
	case m.fresh[k].After(m.set.Now()):
		return m.st.fresh, true
	}
	return lipgloss.Style{}, false
}

// progressWidth is the least room a row's progress is written in: as
// wide as WHY and SIZE.
const progressWidth = 23

// progressOver is where a row's progress is written: over cols[from:to],
// with steal columns more taken from the end of TITLE when they leave too
// little room. It is WHY and SIZE, or REVIEW and SIZE where there is no
// WHY, when the columns have them next to each other, or WHY (REVIEW)
// alone when there is no SIZE, as on a narrow terminal; otherwise every
// column right of TITLE, so that a row shows its result whatever the
// columns are (ADR-007).
func progressOver(cols []column) (from, to, steal int) {
	at := func(id string) int { return slices.IndexFunc(cols, func(c column) bool { return c.id == id }) }
	first := "review"
	if at("why") >= 0 {
		first = "why"
	}
	if i := at(first); i >= 0 {
		switch j := at("size"); {
		case j == i+1:
			return i, j + 1, 0
		case j < 0:
			return i, i + 1, 0
		}
	}
	from, to = at("title")+1, len(cols)
	// The room is the cells' widths and the gaps between them; with no cell
	// at all, the gap before the progress is taken from TITLE too.
	room := -2
	for _, c := range cols[from:to] {
		room += c.width + 2
	}
	if room < progressWidth {
		// Never all of TITLE.
		steal = min(progressWidth-room, cols[from-1].width-1)
	}
	return from, to, steal
}

// repoName is a pull request's repository as the PR column shows it:
// without the owner for the home owners, or while an owner is chosen, and
// none while a repository is, which the header says.
func (m *Model) repoName(p model.PR) string {
	switch {
	case m.scoped() && m.set.Scope == ScopeRepo:
		return ""
	case m.scoped() && m.set.Scope == ScopeOwner:
		return p.Key.Repo
	}
	if slices.Contains(m.set.HomeOwners, p.Key.Owner) {
		return p.Key.Repo
	}
	return p.Key.Repository()
}

// rowStart is what a row starts with, rowLead cells: the cursor and the
// row's mark.
func (m *Model) rowStart(r row, sel bool) string {
	p, st := r.pr, m.st
	cursor, mark := " ", " "
	if sel {
		cursor = st.blue.Render("▎")
	}
	switch {
	case r.gone:
		// Kept for the cursor after its pull request left the list.
		mark = st.dim.Render("−")
	case m.selected[p.Key] == byHand:
		mark = st.mauve.Render("✓")
	case m.selected[p.Key] == byClaude:
		mark = st.teal.Render("✓")
	case m.answering(p.Key):
		mark = st.mauve.Render(m.claudeFrame())
	case m.chats[p.Key] != nil && m.chats[p.Key].unseen:
		mark = st.mauve.Render("✦")
	case r.ex.excluded():
		// Shown with a, as a row the exclusion leaves out.
		mark = st.dim.Render("⊘")
	case r.ex.pending && !m.set.Shimmer:
		// An exclusion rule cannot tell yet; with shimmer, the light
		// over the pull request says so instead.
		mark = st.yellow.Render("?")
	case func() bool { _, ok := m.unread[p.Key]; return ok }():
		mark = st.blue.Render("●")
	}
	return cursor + " " + mark + " "
}

// prCell is the PR cell of a row, w cells wide: the repository and the
// number. When they do not fit, the repository is cut and the number kept,
// since the number is what tells two pull requests of a repository apart.
func (m *Model) prCell(r row, w int) string {
	p, st := r.pr, m.st
	repo := m.repoName(p)
	name, num := st.sub1, st.muted
	if p.Draft || r.ex.excluded() || r.gone {
		name, num = st.dim, st.dim
	}
	number := fmt.Sprintf("#%d", p.Key.Number)
	if room := w - lipgloss.Width(number); lipgloss.Width(repo) > room && room >= 2 {
		repo = ansi.Truncate(repo, room, "…")
	}
	// A row an exclusion rule cannot tell yet may leave once what the
	// rule waits for is read.
	if (m.answering(p.Key) || r.ex.pending) && m.set.Shimmer {
		return m.shimmerParts(styled{repo, name}, styled{number, num})
	}
	return name.Render(repo) + num.Render(number)
}

func (m *Model) cell(id string, r row, sel bool, n int) string {
	p, st := r.pr, m.st
	switch id {
	case "title":
		if m.merged[p.Key] {
			return st.dim.Render(shownTitle(p.Title))
		}
		switch {
		case p.State == model.StateMerged || p.State == model.StateClosed:
			return st.dim.Render(shownTitle(p.Title)) + " " + st.dim.Render(strings.ToLower(string(p.State)))
		case p.Draft:
			return st.dim.Render(shownTitle(p.Title))
		}
		return st.text.Render(shownTitle(p.Title))
	case "author":
		return m.author(p).text
	case "ci", "merge", "review", "size":
		if !p.HeavyRead() {
			// Nothing in a cell moves: the status line tells how far the
			// reading is (ADR-050). ⋅, not ·, which is East Asian
			// Ambiguous and would move the columns after it.
			return st.dim.Render("⋅")
		}
	}
	switch id {
	case "ci":
		if mi, ok := m.cache.info[p.Key]; ok && (p.Checks == model.CheckPending || p.Checks == model.CheckExpected) &&
			plan.AwaitingApproval(mi.Checks, m.set.Plan.ApprovalChecks) {
			return st.muted.Render("◌")
		}
		return m.ciMark(p.Checks)
	case "merge":
		if p.State != model.StateOpen {
			return ""
		}
		return m.mergeMark(p.Merge)
	case "review":
		s := m.decisionMark(p.Decision)
		if r, ok := p.ReviewBy(m.viewer); ok && m.viewer != "" {
			s += " " + st.me.Render("me"+reviewMark[r.State])
		}
		return s
	case "why":
		s := m.why(r)
		switch {
		case r.notif != nil:
			return st.sub0.Render(s)
		case s == "you":
			return st.me.Render(s)
		}
		return st.muted.Render(s)
	case "size":
		if p.Additions == 0 && p.Deletions == 0 && p.ChangedFiles == 0 {
			return ""
		}
		return st.green.Render(fmt.Sprintf("+%d", p.Additions)) + " " + st.red.Render(fmt.Sprintf("−%d", p.Deletions))
	case "age":
		if p.Updated.IsZero() {
			return ""
		}
		age := m.set.Now().Sub(p.Updated)
		if m.set.StaleDays > 0 && age > time.Duration(m.set.StaleDays)*24*time.Hour {
			return st.yellow.Render(shortAge(age))
		}
		return st.muted.Render(shortAge(age))
	}
	return ""
}

var reviewMark = map[model.ReviewState]string{
	model.ReviewApproved:         "✓",
	model.ReviewChangesRequested: "±",
	model.ReviewCommented:        "…",
}

func (m *Model) ciMark(c model.CheckState) string {
	switch c {
	case model.CheckSuccess:
		return m.st.green.Render("✓")
	case model.CheckFailure, model.CheckError:
		return m.st.red.Render("✗")
	case model.CheckPending, model.CheckExpected:
		return m.st.yellow.Render("●")
	}
	return m.st.dim.Render("·")
}

// mergeMark says what keeps GitHub from merging a pull request that its
// other columns do not: a conflict with its base, or being behind it. What
// blocks it otherwise (reviews, checks) is in CI and REVIEW, and one that
// would merge shows nothing. Unknown is GitHub still working it out.
func (m *Model) mergeMark(s model.MergeState) string {
	switch s {
	case model.MergeDirty:
		return m.st.red.Render("✗")
	case model.MergeBehind:
		return m.st.yellow.Render("↓")
	case model.MergeUnknown:
		return m.st.dim.Render("·")
	}
	return ""
}

func (m *Model) decisionMark(d model.ReviewDecision) string {
	switch d {
	case model.DecisionApproved:
		return m.st.green.Render("✓")
	case model.DecisionChangesRequested:
		return m.st.red.Render("±")
	case model.DecisionReviewRequired:
		return m.st.muted.Render("○")
	}
	return m.st.dim.Render("·")
}

// shortAge writes a duration as 5m, 3h, 2d, 4mo or 1y.
func shortAge(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%dm", max(1, int(d.Minutes())))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	case d < 365*24*time.Hour:
		return fmt.Sprintf("%dmo", int(d.Hours()/24/30))
	}
	return fmt.Sprintf("%dy", int(d.Hours()/24/365))
}

// firstKey is an action's first key, for a hint.
func (m *Model) firstKey(a keymap.Action) string {
	if ks := m.keys.Keys(a); len(ks) > 0 {
		return ks[0]
	}
	return "(unbound)"
}

// why is why a row's pull request is in its list, as the WHY column says:
// the reason of its notification, you, or the teams asked.
func (m *Model) why(r row) string {
	if r.notif != nil {
		return strings.TrimSuffix(r.notif.Reason, "_requested")
	}
	return searchWhy(r.pr, m.viewer)
}

func searchWhy(p model.PR, viewer string) string {
	if p.RequestedFrom(viewer) {
		return "you"
	}
	var teams []string
	for _, rq := range p.Requested {
		if rq.Team {
			teams = append(teams, "@"+rq.Login)
		}
	}
	if len(teams) == 0 {
		return ""
	}
	s := teams[0]
	if len(teams) > 1 {
		s += fmt.Sprintf(" +%d", len(teams)-1)
	}
	return s
}

// tabKey is the tab, counted from 0, that the key matched by is goes to
// (tab_1 to tab_9), or -1.
func tabKey(is func(keymap.Action) bool) int {
	for i := range 9 {
		if is(keymap.Action(fmt.Sprintf("tab_%d", i+1))) {
			return i
		}
	}
	return -1
}

// hasTabFor reports whether a is no key to a tab, or one to a tab there
// is, so the ? list leaves out the numbers of tabs not in the config.
func (m *Model) hasTabFor(a keymap.Action) bool {
	var n int
	if _, err := fmt.Sscanf(string(a), "tab_%d", &n); err != nil {
		return true
	}
	return n <= len(m.tabs)
}
