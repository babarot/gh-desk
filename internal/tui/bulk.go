package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/babarot/gh-desk/internal/claude"
	"github.com/babarot/gh-desk/internal/logging"
	"github.com/babarot/gh-desk/internal/model"
	"github.com/babarot/gh-desk/internal/plan"
	"github.com/babarot/gh-desk/internal/runner"
	"github.com/babarot/gh-desk/internal/tui/keymap"
)

// bulk is the confirm popup of a review, a merge or a ready for review, of
// one pull request or of every one selected. It reads each pull request
// again, decides what to do with it, and lists that, with the reason for
// every one it skips.
type bulk struct {
	kind runner.Kind
	// review is what a popup of a review sends; an approval from A has
	// no body.
	review runner.ReviewText
	items  []bulkItem
	// loading is set until every read is back; left counts them.
	loading bool
	left    int
	err     error
	// offset is the first line of the popup's body shown, and rows how
	// many lines of it the popup last showed.
	offset         int
	rows           int
	includeFailing bool
	// waitJobs is set while approvals wait for the jobs at work on their
	// head, as they do unless the user says otherwise.
	waitJobs bool
	// notes is how far Claude has read the release notes of the bot pull
	// requests to merge, and notesErr why it could not.
	notes    notesState
	notesErr string
	// by is the request Claude picked the pull requests for, empty when
	// the user picked them.
	by string
	// tookOver is set when this gh-desk took the record of pending
	// merges over while the popup was open.
	tookOver bool
	// close is the comment and the branch of a close popup; nil for
	// another kind.
	close *closeForm
	// retry is set when the popup tries a stopped action again, which is
	// then no longer left to try.
	retry bool
	// buttonsAt is the line of the popup its buttons are on, -1 while it
	// shows none, and yes and no the cells of that line, from the left of
	// what the box holds, that the button confirming and the one closing
	// take: written as it is drawn, for the mouse.
	buttonsAt int
	yes, no   [2]int
	// yesUntil is set by a click on the button that confirms: a second
	// click on it before then confirms (ADR-133). Any other input lets it
	// go.
	yesUntil time.Time
}

type notesState int

const (
	notesOff notesState = iota
	notesReading
	notesRead
	notesFailed
)

type bulkItem struct {
	pr model.PR
	mi model.MergeInfo
	// read is set once its read is back, and ok when it found it.
	read bool
	ok   bool
	d    plan.Decision
	// moved is set when the head is not the one the list read, so the
	// diff the user looked at is not what would be approved or merged.
	moved bool
	// running is set when another batch is still working on it.
	running bool
	// noWait is set when the merge would wait while another gh-desk
	// holds the record of pending merges.
	noWait bool
	// closing is what a close popup would do to it.
	closing plan.Close
}

// goes reports whether the item is acted on.
func (it bulkItem) goes() bool {
	if !it.ok || it.moved || it.running || it.noWait {
		return false
	}
	return it.d.Step != plan.StepSkip
}

// approves reports whether the popup sends approvals.
func (b *bulk) approves() bool {
	return b.kind == runner.Review && b.review.Event == model.EventApprove
}

// waits reports whether its approvals wait for the jobs.
func (b *bulk) waits() bool { return b.approves() && b.waitJobs }

// atWork counts the pull requests read with jobs at work on their head.
func (b *bulk) atWork() int {
	n := 0
	for _, it := range b.items {
		if it.ok && plan.JobsRunning(it.mi, plan.Trigger{}, time.Time{}) {
			n++
		}
	}
	return n
}

// jobsFailed counts, in a merge, the pull requests read that only jobs
// GitHub does not block on stopped: those including failing ones lets in
// (ADR-132).
func (b *bulk) jobsFailed() int {
	if b.kind != runner.Merge {
		return 0
	}
	n := 0
	for _, it := range b.items {
		if it.ok && plan.OnlyJobsFailed(it.mi) {
			n++
		}
	}
	return n
}

// verb names what the popup does, in its title and question.
func (b *bulk) verb() string { return kindVerb(b.kind, b.review.Event) }

// kindVerb names what a batch of kind does; a review by its event.
func kindVerb(kind runner.Kind, ev model.ReviewEvent) string {
	if kind == runner.Review {
		return sentWord(false, ev)
	}
	return bulkVerbs[kind]
}

// lockedOut reports whether it is skipped only because the merge would
// wait while another gh-desk holds the record of pending merges.
func (it bulkItem) lockedOut() bool {
	return it.ok && !it.moved && !it.running && it.noWait
}

// why is why it is skipped; refresh names the key that reads it again,
// and locked the gh-desk holding the record of pending merges.
func (it bulkItem) why(refresh, locked string) string {
	switch {
	case !it.ok:
		return "could not read it"
	case it.moved:
		return "changed since it was read · " + refresh + " to read again"
	case it.running:
		return "already running"
	case it.noWait:
		return locked + " · " + waitWord(it.d.Step)
	}
	return it.d.Reason
}

type bulkInfoMsg struct {
	b   *bulk
	ids []string
	got map[string]model.MergeInfo
	err error
}

// The popup reads its pull requests again a few at a time, side by side,
// so the rows fill in as they come and the whole is sooner than one read.
const (
	bulkBatch    = 5
	bulkInFlight = 10
)

// startBulk opens the popup of a merge or a ready for review for the
// selected pull requests, or for the one under the cursor when none is
// selected.
func (m *Model) startBulk(kind runner.Kind) tea.Cmd {
	if kind == runner.Merge {
		// The gh-desk holding the record may have quit since.
		return tea.Batch(m.takeLock(), m.startBulkOf(kind, runner.ReviewText{}))
	}
	return m.startBulkOf(kind, runner.ReviewText{})
}

// startApprove opens the popup of an approval with no body: a review
// written by A, which skips the text.
func (m *Model) startApprove() tea.Cmd {
	return m.startBulkOf(runner.Review, runner.ReviewText{Event: model.EventApprove})
}

// startBulkOf opens the popup of kind for what startBulk chose.
func (m *Model) startBulkOf(kind runner.Kind, rv runner.ReviewText) tea.Cmd {
	var prs []model.PR
	if len(m.selected) > 0 {
		for _, t := range m.tabs {
			for _, p := range m.allOf(t) {
				if m.isSelected(p.Key) && !containsKey(prs, p.Key) {
					prs = append(prs, p)
				}
			}
		}
	} else if p, _, ok := m.currentPR(); ok {
		if kind == runner.Review && rv.Event == model.EventApprove && m.own(p) {
			m.refuse("you cannot approve your own pull request")
			return nil
		}
		prs = []model.PR{p}
	}
	return m.startBulkFor(kind, rv, prs)
}

// startBulkFor opens the confirm popup for prs; rv is the review a popup
// of a review sends.
func (m *Model) startBulkFor(kind runner.Kind, rv runner.ReviewText, prs []model.PR) tea.Cmd {
	if len(prs) == 0 {
		return nil
	}
	b := &bulk{kind: kind, review: rv, loading: true, waitJobs: true}
	var ids []string
	for _, p := range prs {
		pg, inBatch := m.progress[p.Key]
		b.items = append(b.items, bulkItem{pr: p, running: inBatch && pg.result == runner.Running})
		if p.ID != "" {
			ids = append(ids, p.ID)
		}
	}
	m.bulk = b
	// Many selected: bigger batches, so no more than bulkInFlight reads
	// are on their way at once.
	size := max(bulkBatch, (len(ids)+bulkInFlight-1)/bulkInFlight)
	var cmds []tea.Cmd
	for len(ids) > 0 {
		n := min(size, len(ids))
		part := ids[:n]
		ids = ids[n:]
		b.left++
		cmds = append(cmds, func() tea.Msg {
			got, err := m.src.MergeInfo(m.ctx, part, true)
			return bulkInfoMsg{b, part, got, err}
		})
	}
	if b.left == 0 {
		b.loading = false
		for i := range b.items {
			b.items[i].read = true
		}
	}
	return tea.Batch(cmds...)
}

func containsKey(prs []model.PR, k model.PRKey) bool {
	for _, p := range prs {
		if p.Key == k {
			return true
		}
	}
	return false
}

// allOf is every pull request a tab holds, filtered or not. Every one has
// a section to go in, other at the least (plan.Layout).
func (m *Model) allOf(t *tab) []model.PR {
	if !t.inbox {
		return t.prs
	}
	var out []model.PR
	for _, n := range t.notifs {
		if p, ok := m.knownPR(n.Key); ok {
			out = append(out, p)
		}
	}
	return out
}

func (m *Model) bulkInfo(msg bulkInfoMsg) tea.Cmd {
	b := msg.b
	if m.bulk != b {
		return nil
	}
	b.left--
	b.loading = b.left > 0
	if msg.err != nil {
		b.err = msg.err
	}
	asked := map[string]bool{}
	for _, id := range msg.ids {
		asked[id] = true
	}
	for i := range b.items {
		it := &b.items[i]
		if !asked[it.pr.ID] {
			continue
		}
		it.read = true
		it.mi, it.ok = msg.got[it.pr.ID]
		if it.ok {
			m.cache.info[it.pr.Key] = it.mi
			it.moved = it.mi.State == model.StateOpen && it.mi.HeadOID != it.pr.HeadOID
		}
	}
	if b.loading {
		m.decideBulk()
		return nil
	}
	// A pull request with no ID is never read.
	for i := range b.items {
		b.items[i].read = true
	}
	m.decideBulk()
	if b.kind == runner.Close {
		return m.readBasedOn(b)
	}
	return m.readNotes(b)
}

// notesID names what Claude said of a pull request's release notes at a
// head, so another popup does not ask again.
func notesID(p model.PR) string { return p.Key.String() + "@" + p.HeadOID }

// readNotes has Claude read the release notes of the bot pull requests a
// merge popup would merge, and mark those that need care. It only marks:
// what is merged is still the user's choice.
func (m *Model) readNotes(b *bulk) tea.Cmd {
	if b.kind != runner.Merge || !m.set.ReleaseNotes || m.claude == nil {
		return nil
	}
	var ask []model.PR
	for _, it := range b.items {
		if _, known := m.cautions[notesID(it.pr)]; it.goes() && it.pr.AuthorIsBot && !known {
			ask = append(ask, it.pr)
		}
	}
	if len(ask) == 0 {
		for _, it := range b.items {
			if _, known := m.cautions[notesID(it.pr)]; known {
				b.notes = notesRead
			}
		}
		return nil
	}
	b.notes = notesReading
	return func() tea.Msg {
		var ids []string
		for _, p := range ask {
			ids = append(ids, p.ID)
		}
		bodies, err := m.src.Bodies(m.ctx, ids)
		if err != nil {
			return notesMsg{b: b, err: err}
		}
		var ns []claude.Notes
		for _, p := range ask {
			ns = append(ns, claude.Notes{Key: p.Key, Title: p.Title, Body: bodies[p.ID]})
		}
		a, err := m.claude.Once(m.ctx, "", claude.NotesPrompt(ns, m.set.Language), claude.NotesSchema)
		if err != nil {
			return notesMsg{b: b, err: err}
		}
		cs, err := claude.ParseCautions(a, ns)
		return notesMsg{b: b, asked: ask, cautions: cs, err: err}
	}
}

type notesMsg struct {
	b        *bulk
	asked    []model.PR
	cautions []claude.Caution
	err      error
}

func (m *Model) notesRead(msg notesMsg) tea.Cmd {
	if msg.err != nil {
		m.log.Warn("release notes", "err", claude.Brief(msg.err))
		msg.b.notes, msg.b.notesErr = notesFailed, msg.err.Error()
		return nil
	}
	why := map[model.PRKey]string{}
	for _, c := range msg.cautions {
		why[c.Key] = c.Why
	}
	for _, p := range msg.asked {
		m.cautions[notesID(p)] = why[p.Key]
	}
	m.log.Info("release notes read", logging.KeyOp, "release-notes", "prs", len(msg.asked), "cautions", len(why))
	msg.b.notes = notesRead
	return nil
}

func (m *Model) decideBulk() {
	b := m.bulk
	for i := range b.items {
		it := &b.items[i]
		it.noWait = false
		if !it.ok {
			continue
		}
		switch b.kind {
		case runner.Review:
			it.d = plan.ForReview(it.mi, it.pr, m.viewer, b.review.Event, b.includeFailing, m.set.Plan)
			if b.waits() {
				it.d = plan.AfterJobs(it.d, it.mi, plan.Trigger{}, time.Time{}, b.includeFailing)
				it.noWait = it.d.Step == plan.StepWait && !m.set.CanWait
			}
		case runner.Ready:
			it.d = plan.ForReady(it.mi, it.pr, m.viewer)
		case runner.ToDraft:
			it.d = plan.ForDraft(it.mi, it.pr, m.viewer)
		case runner.Comment:
			it.d = plan.ForComment(it.mi)
		case runner.Close:
			it.closing = b.close.decide(it.mi)
			it.d = plan.Decision{Reason: it.closing.Reason, Notes: it.closing.Notes}
			if it.closing.Skip {
				it.d.Step = plan.StepSkip
			}
		default:
			it.d = plan.ForMerge(it.mi, it.pr, m.viewer, m.set.Plan, b.includeFailing)
			switch it.d.Step {
			case plan.StepWait, plan.StepUpdate, plan.StepAutoMerge:
				it.noWait = !m.set.CanWait
			}
		}
	}
}

// bulkSpec is the confirm popup as the shared popup layer reads it: a body
// of what each pull request will have done to it, the write it asks to
// confirm once every one is read again, and its own keys for what may be
// changed of the write (ADR-125). Its text box, while it has the focus,
// is read first, as the layer reads a text box with the focus.
func (m *Model) bulkSpec() popupSpec {
	b := m.bulk
	var own []ownKey
	var text *popupText
	if b.close != nil {
		text = m.closeText(b.close)
	}
	// While the comment has the focus the popup has no keys of its own: a
	// letter is typed, and none confirms (ADR-066).
	writing := text != nil && text.focused
	if b.jobsFailed() > 0 && !b.loading {
		own = append(own, ownKey{action: "include_failing", hide: true, run: func() tea.Cmd {
			b.includeFailing = !b.includeFailing
			m.decideBulk()
			return nil
		}})
	}
	if b.approves() && !b.loading && !writing {
		own = append(own, ownKey{action: "include_failing", hide: true, run: func() tea.Cmd {
			b.includeFailing = !b.includeFailing
			m.decideBulk()
			return nil
		}})
		if b.atWork() > 0 {
			own = append(own, ownKey{action: "wait_for_checks", hide: true, run: func() tea.Cmd {
				b.waitJobs = !b.waitJobs
				m.decideBulk()
				return nil
			}})
		}
	}
	if b.close != nil && !writing {
		own = append(own, ownKey{action: "delete_branch", run: func() tea.Cmd {
			b.close.del = !b.close.del
			m.decideBulk()
			return nil
		}})
	}
	// The body tells the keys of failing checks and of waiting, beside what
	// they change; nothing can be confirmed until every pull request is
	// read again.
	var question *popupQuestion
	if !writing && !b.loading {
		question = &popupQuestion{confirm: func() tea.Cmd {
			if b.loading {
				return nil
			}
			return m.runBulk()
		}}
	}
	closeWords := "no"
	if b.loading {
		closeWords = "cancel"
	}
	closeBulk := func() {
		// A review being written is under the popup, and comes back.
		if b.close != nil {
			m.unsentClose = b.close.ta.Value()
		}
		m.bulk = nil
		m.say("canceled")
	}
	// The buttons take their clicks, then the check and the text box of a
	// close.
	mouse := func(msg tea.MouseMsg) (tea.Cmd, bool) {
		if cmd, ok := m.bulkButtonMouse(msg, question, closeBulk); ok {
			return cmd, true
		}
		if b.close != nil {
			return m.closeMouse(msg)
		}
		return nil, false
	}
	return popupSpec{
		mouse: mouse,
		draw: func() ([]string, int) {
			lines, at := m.renderBulk(), -1
			if f := b.close; f != nil && f.editing {
				at = f.at
			}
			return lines, at
		},
		closeWords: closeWords,
		question:   question,
		// Kept within the body when it is drawn.
		body:  &popupBody{scroll: func(d int) { b.offset = max(b.offset+d, 0) }, page: b.rows},
		own:   own,
		text:  text,
		close: closeBulk,
	}
}

// bulkButtonMouse takes a click on the confirm popup's buttons: the one
// that closes it closes it, as esc does, and the one that confirms waits
// for a second click, which confirms as the key does (ADR-133). Any click
// or turn of the wheel lets a wait go. ok is false off the buttons.
func (m *Model) bulkButtonMouse(msg tea.MouseMsg, q *popupQuestion, closeBulk func()) (tea.Cmd, bool) {
	b := m.bulk
	waited := b.yesUntil
	b.yesUntil = time.Time{}
	c, click := msg.(tea.MouseClickMsg)
	if !click || c.Button != tea.MouseLeft || q == nil || b.buttonsAt < 0 || !m.popupAt.has(c.X, c.Y) || c.Y-m.popupAt.y != b.buttonsAt {
		return nil, false
	}
	// Past the box's left edge and the space after it.
	switch x := c.X - m.popupAt.x - 2; {
	case x >= b.yes[0] && x < b.yes[1]:
		now := m.set.Now()
		if now.Before(waited) {
			return q.confirm(), true
		}
		b.yesUntil = now.Add(armedFor)
		return m.after(armedFor, disarmMsg{}), true
	case x >= b.no[0] && x < b.no[1]:
		closeBulk()
		return nil, true
	}
	return nil, false
}

// bulkButtons is the line of the confirm popup's buttons, for a write
// named words: the one that closes, then the one that confirms, saying so
// while it waits for its second click. It writes where they are drawn for
// the mouse. The one that confirms is the last, so that it grows to the
// right as it waits, and no cell of the one that closes ever becomes its.
func (m *Model) bulkButtons(words string, inner int) string {
	b, st := m.bulk, m.st
	no := st.muted.Render("[ cancel ]")
	yes := st.key.Render("[ " + words + " ]")
	if m.set.Now().Before(b.yesUntil) {
		yes = st.peach.Bold(true).Render("[ click again to " + words + " ]")
	}
	gap := "   "
	nw := lipgloss.Width(no)
	// Only the cells drawn: the box cuts the line to what it holds.
	b.no = [2]int{0, min(nw, inner)}
	b.yes = [2]int{min(nw+len(gap), inner), min(nw+len(gap)+lipgloss.Width(yes), inner)}
	return no + gap + yes
}

// runBulk starts the batch: the pull requests of the popup leave the
// selection, whatever becomes of them (ADR-094). What it skips keeps its
// reason on its row; what it acts on shows its progress there.
// A review being written under the popup is closed once its batch starts;
// with nothing to do, it is left open.
func (m *Model) runBulk() tea.Cmd {
	b := m.bulk
	if b.retry {
		m.retry = nil
	}
	spent := make([]model.PRKey, len(b.items))
	for i, it := range b.items {
		spent[i] = it.pr.Key
	}
	m.spend(spent)
	var items []runner.Item
	bs := &batchState{kind: b.kind, review: b.review, byClaude: b.by != "", goes: map[model.PRKey]bool{}, done: map[model.PRKey]progress{}}
	for _, it := range b.items {
		if it.goes() {
			items = append(items, runner.Item{PR: it.pr, Head: it.mi.HeadOID, AutoMerge: it.d.Step == plan.StepAutoMerge,
				Wait: b.waits(), IncludeFailing: b.includeFailing})
			bs.goes[it.pr.Key] = true
			bs.order = append(bs.order, it.pr.Key)
			continue
		}
		why := it.why(m.firstKey("refresh"), m.lockedBy())
		// The row says why for a while; the log keeps it.
		m.log.Info("pr skipped", logging.KeyOp, b.verb(), logging.KeyPR, it.pr.Key.String(), "why", why)
		pg := progress{text: "– " + why, result: runner.Skipped}
		if it.lockedOut() {
			// The row has room for the reason only; the rest is on the
			// status line when the cursor is on it.
			pg.text, pg.detail, pg.locked = "– "+m.lockedBy(), m.lockedDetail(it.pr.Key, it.d.Step), true
		}
		m.progress[it.pr.Key] = pg
		bs.skipped = append(bs.skipped, noteItem{key: it.pr.Key, text: "skipped: " + why, result: runner.Skipped})
	}
	m.bulk = nil
	if len(items) == 0 && b.close != nil {
		// Nothing was sent, so the comment is kept as on esc.
		m.unsentClose = b.close.ta.Value()
	}
	if len(items) == 0 {
		if m.rowResult() != "" {
			m.movedOnto()
		} else {
			m.say("nothing to do")
		}
		return nil
	}
	for _, it := range items {
		m.hold(it.PR.Key)
		m.progress[it.PR.Key] = progress{text: "queued"}
	}
	var id string
	var ch <-chan runner.Event
	switch {
	case b.kind == runner.Review:
		m.compose = nil
		id, ch = m.run.StartReview(m.ctx, b.review, items)
	case b.kind == runner.Comment:
		m.compose = nil
		bs.comment = b.review.Body
		id, ch = m.run.StartComment(m.ctx, b.review.Body, items)
	case b.close != nil:
		ct := b.close.text()
		bs.comment, bs.deleteBranch = ct.Body, ct.DeleteBranch
		m.unsentClose = ""
		id, ch = m.run.StartClose(m.ctx, ct, items)
	default:
		id, ch = m.run.Start(m.ctx, b.kind, items)
	}
	m.addBatch(id, bs)
	return listen(id, ch)
}

// renderBulk draws the confirm popup.
func (m *Model) renderBulk() []string {
	b, st := m.bulk, m.st
	b.buttonsAt = -1
	// As wide as the popup a review is written in, whose place it takes.
	w := m.popupWidth(true)
	verb := b.verb()
	if b.kind == runner.Merge {
		ready, approve := false, false
		for _, it := range b.items {
			if it.ok && it.goes() {
				ready, approve = ready || it.d.Ready, approve || it.d.Approve
			}
		}
		switch {
		case ready && approve:
			verb = "ready, approve and merge"
		case ready:
			verb = "ready and merge"
		case approve:
			verb = "approve and merge"
		}
	}
	inner := w - 4
	var lines []string
	if m.set.Offline && b.kind == runner.Merge {
		lines = append(lines, wrapped(st.dim, previewAssumes, inner)...)
		lines = append(lines, "")
	}
	if b.tookOver {
		lines = append(lines, wrapped(st.teal, "↻ The other gh-desk quit; this one runs the merges that wait now.", inner)...)
		lines = append(lines, "")
	}
	if b.by != "" {
		lines = append(lines, hang(st.teal.Render("✧ picked by Claude")+st.muted.Render(": "), st.muted.Render("“"+safeLine(firstLine(b.by))+"”"), inner)...)
		lines = append(lines, "")
	}
	if body := b.review.Body; body != "" {
		lines = append(lines, bodyExcerpt(st, body, inner)...)
		lines = append(lines, "")
	}
	if b.err != nil {
		lines = append(lines, wrapped(st.red, "could not read them all: "+b.err.Error(), inner)...)
	}
	goes := 0
	// The steps taken by any pull request that goes, said once below the
	// list rather than under each.
	auto, readies, admin, queue := false, false, false, false
	failing := 0
	for _, it := range b.items {
		if it.goes() {
			goes++
			auto = auto || it.d.Step == plan.StepAutoMerge
			queue = queue || b.kind == runner.Merge && it.d.Queue
			if b.kind == runner.Merge {
				readies = readies || it.d.Ready
				admin = admin || it.d.Admin || it.d.AdminLater
			}
		}
		if it.ok && (plan.Failing(it.mi) || b.waits() && len(plan.FailedJobs(it.mi)) > 0) {
			failing++
		}
	}
	rows := make([]bulkRow, 0, len(b.items))
	for _, it := range b.items {
		mark, title := st.dim.Render("·"), st.dim.Render(shownTitle(it.pr.Title))
		var what []string
		switch {
		case !it.read:
			// Shown from the list until it is read again. Nothing on it
			// moves: the spinner at the foot is the one the popup has.
			mark, title, what = st.dim.Render("·"), st.muted.Render(shownTitle(it.pr.Title)), []string{st.dim.Render("reading…")}
		case it.goes():
			mark, title = st.mauve.Render("✓"), st.sub1.Render(shownTitle(it.pr.Title))
			switch b.kind {
			case runner.Review, runner.Ready, runner.ToDraft, runner.Comment:
				style := st.green
				if it.d.Step == plan.StepWait {
					style = m.stepStyle(it.d.Step)
				}
				var steps []string
				for s := range strings.SplitSeq(it.d.Reason, " → ") {
					steps = append(steps, style.Render(s))
				}
				what = m.arrowed(steps)
			case runner.Close:
				what = m.closeWhat(it.closing)
			default:
				var steps []string
				if it.d.Ready {
					steps = append(steps, st.green.Render("ready"))
				}
				if it.d.Approve {
					steps = append(steps, st.green.Render("approve"))
				}
				for s := range strings.SplitSeq(it.d.Reason, " → ") {
					steps = append(steps, m.stepStyle(it.d.Step).Render(s))
				}
				what = m.arrowed(steps)
				if w := m.unusualMethod(it.d); w != "" {
					what = append(what, st.dim.Render("("+w+")"))
				}
			}
		default:
			why := it.why(m.firstKey("refresh"), m.lockedBy())
			what = []string{st.dim.Render("skip · ") + st.red.Render(why)}
			if rest, ok := strings.CutPrefix(why, "locked"); ok && it.lockedOut() {
				what = []string{st.dim.Render("skip · ") + st.peach.Render("locked") + st.red.Render(rest)}
			}
		}
		r := bulkRow{pr: it.pr, mark: mark, title: title, what: what}
		if it.goes() {
			// On lines of their own, so a long one does not take the
			// width of the title or of what is done.
			// Every note, since each says something of this pull request a
			// yes agrees to: files marked for attention, a check that failed.
			// What a step means is said once, below the list.
			for _, n := range it.d.Notes {
				r.notes = append(r.notes, bulkNote{"⚠", n, st.yellow})
			}
			// The reason is what to read before merging.
			if why := m.cautions[notesID(it.pr)]; why != "" {
				r.notes = append(r.notes, bulkNote{"⚑", why, st.peach})
			}
		}
		rows = append(rows, r)
	}
	lines = append(lines, m.layoutBulk(rows, inner, len(b.items) == 1)...)
	lines = append(lines, "")
	prose := func(s styleFn, text string) {
		lines = append(lines, wrapped(s, text, inner)...)
	}
	// keyed is a dim line that tells a key of the popup's own: the key is
	// drawn as every key hint is, so it does not sink into the line.
	keyed := func(before string, action keymap.Action, after string) {
		lines = append(lines, hang("", st.dim.Render(safeLine(before))+st.key.Render(m.firstKey(action))+st.dim.Render(safeLine(after)), inner)...)
	}
	if slices.ContainsFunc(b.items, bulkItem.lockedOut) {
		prose(st.peach, "Merges that wait are locked by "+m.lockedHolder()+". Quit it and press "+m.firstKey("merge")+
			" again to wait here, or merge once the checks pass.")
	}
	switch b.notes {
	case notesReading:
		prose(st.dim, "Claude is reading the release notes of the bot pull requests…")
	case notesRead:
		n := 0
		for _, it := range b.items {
			if m.cautions[notesID(it.pr)] != "" && it.goes() {
				n++
			}
		}
		text := "Claude read the release notes: nothing calls for care."
		if n > 0 {
			text = fmt.Sprintf("Claude read the release notes: %d marked ⚑ call for care.", n)
		}
		prose(st.dim, text)
	case notesFailed:
		prose(st.yellow, "Claude could not read the release notes: "+safeLine(b.notesErr))
	}
	if admin {
		prose(st.yellow, "Merging as admin goes past the rules of the base branch.")
	}
	if readies {
		prose(st.yellow, "Marking a draft ready asks for its reviews; it stays ready if the merge stops.")
	}
	if auto {
		prose(st.dim, "Auto-merge also merges commits pushed after it is on, as GitHub does.")
	}
	if queue {
		prose(st.dim, "The merge queue merges after its own checks, by the method its settings name.")
	}
	if n := b.jobsFailed(); n > 0 && !b.loading {
		state := "left out"
		if b.includeFailing {
			state = "included"
		}
		keyed(fmt.Sprintf("%d with failing jobs that are not required are %s · ", n, state), "include_failing", " to change")
	}
	if b.approves() && failing > 0 && !b.loading {
		state := "left out"
		if b.includeFailing {
			state = "included"
		}
		keyed(fmt.Sprintf("%d with failing checks are %s · ", failing, state), "include_failing", " to change")
	}
	if n := b.atWork(); b.approves() && n > 0 && !b.loading {
		switch {
		case b.waitJobs:
			keyed(fmt.Sprintf("%d with checks still running are approved once they pass · ", n), "wait_for_checks", " to approve now")
		default:
			keyed(fmt.Sprintf("%d with checks still running are approved now · ", n), "wait_for_checks", " to wait for the checks")
		}
	}
	switch {
	case b.loading:
	case b.kind == runner.Ready:
		prose(st.dim, "Its reviewers are asked for a review once it is ready. Each acts only on the head shown when it was read.")
	case b.kind == runner.ToDraft:
		prose(st.dim, "A draft cannot be merged until it is marked ready again. Each acts only on the head shown when it was read.")
	case b.close != nil:
		prose(st.dim, m.closeProse())
	case b.kind == runner.Comment:
		prose(st.dim, "Adds the comment to each conversation; a review asked of you stays asked.")
	case b.kind == runner.Review && !b.approves():
		prose(st.dim, "GitHub cannot take a review back. Each is sent on the head shown when it was read.")
	default:
		prose(st.dim, "GitHub cannot take an approval or a merge back. Each acts only on the head shown when it was read.")
	}
	hint := fmt.Sprintf("%s %d of %d? ", verb, goes, len(b.items))
	if len(b.items) == 1 {
		hint = verb + " this pull request? "
	}
	if b.kind == runner.Review && !b.approves() {
		// A verb only for an approval: the others are things sent.
		hint = fmt.Sprintf("send the %s to %d of %d? ", verb, goes, len(b.items))
		if len(b.items) == 1 {
			hint = "send the " + verb + "? "
		}
	}
	if goes == 0 {
		hint = "nothing to do "
	}
	if b.loading {
		// Nothing can be confirmed until every pull request is read again.
		read := 0
		for _, it := range b.items {
			if it.read {
				read++
			}
		}
		what, title := "reading the pull request again…", verb
		if n := len(b.items); n > 1 {
			what, title = fmt.Sprintf("reading %d of %d…", read, n), fmt.Sprintf("%s %d", verb, n)
		}
		foot := m.popupFootLines(m.bulkSpec(), m.steady(st.muted, what)+st.dim.Render(" · "), inner)
		foot, inputAt := m.withCloseFoot(foot, inner)
		out, top := scrollBox(st, title, lines, foot, w, m.popupHeight(), b.offset, keepLines{}, m.scrollKeys())
		b.offset = top
		b.rows = bodyRows(m.popupHeight(), foot)
		m.placeCloseInput(out, foot, inputAt)
		return out
	}
	// While the comment has the focus, the foot tells only how to leave it.
	lead := st.sub0.Render(hint)
	if b.close != nil && b.close.editing {
		lead = ""
	}
	ask := m.popupFootLines(m.bulkSpec(), lead, inner)
	feet := append([]string{""}, ask...)
	// The buttons, while there is something to confirm and the comment of
	// a close does not have the focus.
	buttons := goes > 0 && lead != ""
	if buttons {
		words := verb
		if b.kind == runner.Review && !b.approves() {
			words = "send"
		}
		// A line apart from the question, so that they read as their own row.
		feet = append([]string{"", m.bulkButtons(words, inner), ""}, ask...)
	}
	foot, inputAt := m.withCloseFoot(feet, inner)
	title := verb
	if len(b.items) > 1 {
		title = fmt.Sprintf("%s %d of %d", verb, goes, len(b.items))
	}
	out, top := scrollBox(st, title, lines, foot, w, m.popupHeight(), b.offset, keepLines{}, m.scrollKeys())
	b.offset = top
	b.rows = bodyRows(m.popupHeight(), foot)
	m.placeCloseInput(out, foot, inputAt)
	if buttons {
		// Above the line between them, the question and the bottom edge,
		// the last lines drawn.
		b.buttonsAt = len(out) - 3 - len(ask)
	}
	return out
}

// withCloseFoot puts the check and the text box of a close above foot,
// and says the line of foot the text box starts on; -1 for another kind.
func (m *Model) withCloseFoot(foot []string, inner int) ([]string, int) {
	if m.bulk.close == nil {
		return foot, -1
	}
	pre, at := m.closeFoot(inner)
	return append(pre, foot...), at
}

// placeCloseInput keeps the line of the popup the text box starts on, for
// the cursor: the foot is drawn last, above the bottom edge.
func (m *Model) placeCloseInput(out, foot []string, inputAt int) {
	if inputAt >= 0 {
		f := m.bulk.close
		base := len(out) - 1 - len(foot)
		f.at, f.checkAt = base+inputAt, base+1
	}
}

// bulkRow is a pull request in the confirm popup, styled: what is done
// with it and the notes to read before it is done.
type bulkRow struct {
	pr          model.PR
	mark, title string
	// what is what is done, in pieces joined by a space: a line is broken
	// only between them, so a step is never cut in two or off the popup.
	what  []string
	notes []bulkNote
}

// arrowed is styled steps as pieces of a bulkRow's what, each but the
// last followed by a dim arrow, so the steps read as the words between and
// a broken line ends with the arrow to the next.
func (m *Model) arrowed(steps []string) []string {
	out := make([]string, len(steps))
	for i, s := range steps {
		if i < len(steps)-1 {
			s += m.st.dim.Render(" →")
		}
		out[i] = s
	}
	return out
}

// wrapPieces breaks pieces into lines of at most width cells, only between
// pieces; a piece wider than a line alone is wrapped by itself.
func wrapPieces(pieces []string, width int) []string {
	var lines []string
	cur := ""
	for _, p := range pieces {
		switch {
		case cur == "":
			cur = p
		case ansi.StringWidth(cur)+1+ansi.StringWidth(p) <= width:
			cur += " " + p
		default:
			lines, cur = append(lines, cur), p
		}
		if ansi.StringWidth(cur) > width {
			ls := strings.Split(ansi.Wrap(cur, width, " "), "\n")
			lines, cur = append(lines, ls[:len(ls)-1]...), ls[len(ls)-1]
		}
	}
	return append(lines, cur)
}

type bulkNote struct {
	icon, text string
	style      styleFn
}

// Below these the name and the title are cut too far to tell the pull
// requests apart.
const (
	bulkNameMax  = 36
	bulkTitleMin = 20
)

// layoutBulk lays out the rows of the confirm popup inner cells wide. What
// is done is never cut: it gets its width first, the name its own up to
// bulkNameMax, and the title the rest. When the title would get less than
// bulkTitleMin, and always for a single pull request, what is done goes on
// a line under the pull request's, hung from it like its notes.
func (m *Model) layoutBulk(rows []bulkRow, inner int, single bool) []string {
	st := m.st
	nameW, whatW := 0, 0
	for _, r := range rows {
		nameW = max(nameW, ansi.StringWidth(bulkNumber(r.pr))+ansi.StringWidth(r.pr.Key.Repository()))
		whatW = max(whatW, lipgloss.Width(strings.Join(r.what, " ")))
	}
	nameW = min(nameW, bulkNameMax)
	titleW := inner - 2 - nameW - 1 - 2 - whatW
	under := single || titleW < bulkTitleMin
	var lines []string
	for _, r := range rows {
		head := r.mark + " " + m.bulkName(r.pr, nameW) + " "
		var subs []string
		if under {
			head += ansi.Truncate(r.title, max(inner-lipgloss.Width(head), 1), "…")
			subs = append(subs, "")
		} else {
			head += fit(r.title, titleW) + "  " + strings.Join(r.what, " ")
		}
		lines = append(lines, head)
		for _, n := range r.notes {
			subs = append(subs, n.icon)
		}
		for i := range subs {
			first, rest := treeLines(st, "  ", i == len(subs)-1)
			if under && i == 0 {
				// Broken, never cut: a step cut off would hide what is
				// done, such as a merge as an admin (ADR-075).
				for j, l := range wrapPieces(r.what, max(inner-ansi.StringWidth(first), 1)) {
					if j == 0 {
						lines = append(lines, first+l)
					} else {
						lines = append(lines, rest+l)
					}
				}
				continue
			}
			n := r.notes[i-len(subs)+len(r.notes)]
			for j, l := range wrapText(n.text, inner-4-ansi.StringWidth(n.icon)-1) {
				if j == 0 {
					lines = append(lines, first+n.style.Render(n.icon+" "+l))
				} else {
					lines = append(lines, rest+strings.Repeat(" ", ansi.StringWidth(n.icon)+1)+n.style.Render(l))
				}
			}
		}
	}
	return lines
}

// bulkName is the pull request's owner/repo#n w cells wide. It cuts the
// repository, never the number, which is what tells it apart.
func (m *Model) bulkName(pr model.PR, w int) string {
	repo, num := pr.Key.Repository(), bulkNumber(pr)
	if room := w - ansi.StringWidth(num); ansi.StringWidth(repo) > room {
		repo = ansi.Truncate(repo, max(room, 1), "…")
	}
	return fit(m.st.sub1.Render(repo)+m.st.muted.Render(num), w)
}

func bulkNumber(pr model.PR) string { return fmt.Sprintf("#%d", pr.Key.Number) }

// bulkVerbs name what a popup of each kind does, in its title and question.
var bulkVerbs = map[runner.Kind]string{runner.Merge: "merge", runner.Ready: "mark ready", runner.ToDraft: "convert to draft", runner.Close: "close", runner.Comment: "comment"}

func (m *Model) stepStyle(s plan.Step) styleFn {
	switch s {
	case plan.StepMerge, plan.StepEnqueue:
		return m.st.green
	case plan.StepAutoMerge, plan.StepQueued:
		return m.st.teal
	}
	return m.st.yellow
}
