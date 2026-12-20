package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/babarot/gh-desk/internal/model"
	"github.com/babarot/gh-desk/internal/runner"
	"github.com/babarot/gh-desk/internal/tui/keymap"
)

func mouseAt(m *Model, msg tea.Msg) {
	_, cmd := m.Update(msg)
	run(m, cmd)
}

// clickTwice clicks at x, y twice, as a link wants to open its page.
func clickTwice(m *Model, x, y int) {
	mouseAt(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	mouseAt(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
}

// lineOf is the first line of the screen that has s, and where s starts
// in it.
func lineOf(t *testing.T, m *Model, s string) (x, y int) {
	t.Helper()
	for y, l := range strings.Split(screen(m), "\n") {
		if before, _, ok := strings.Cut(l, s); ok {
			return len([]rune(before)), y
		}
	}
	t.Fatalf("%q is not on the screen:\n%s", s, screen(m))
	return 0, 0
}

func TestClickTab(t *testing.T) {
	m := start(t, fixture(), keymap.Default())
	x, y := lineOf(t, m, "3 involved")
	mouseAt(m, tea.MouseClickMsg{X: x + 2, Y: y, Button: tea.MouseLeft})
	if m.cur != 2 {
		t.Fatalf("tab = %d, want 2", m.cur)
	}
}

func TestClickRowAndDoubleClick(t *testing.T) {
	m := start(t, fixture(), keymap.Default())
	x, y := lineOf(t, m, "▸ requested from a team")
	mouseAt(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if r, _ := m.current(); r.kind != rowGroup {
		t.Fatalf("row = %+v, want the team group", r)
	}
	// A single click on a group unfolds it, and another folds it again.
	if !strings.Contains(screen(m), "settings") {
		t.Fatalf("the team group did not unfold:\n%s", screen(m))
	}
	x, y = lineOf(t, m, "▾ requested from a team")
	mouseAt(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if strings.Contains(screen(m), "settings") {
		t.Fatalf("the team group did not fold:\n%s", screen(m))
	}
	mouseAt(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})

	x, y = lineOf(t, m, "Add retries")
	mouseAt(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if m.menu != nil {
		t.Fatal("a single click opened the menu")
	}
	mouseAt(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if p, _, _ := m.currentPR(); m.menu == nil || p.Key != key("acme", "api", 12) {
		t.Fatalf("menu = %v, cursor on %v; want the menu of acme/api#12", m.menu, p.Key)
	}
}

func TestClickPaneTab(t *testing.T) {
	m := start(t, fixture(), keymap.Default())
	x, y := lineOf(t, m, "diff (2)")
	mouseAt(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if m.pane.mode != paneDiff || m.dragging {
		t.Fatalf("mode = %v, dragging = %v; want the diff", m.pane.mode, m.dragging)
	}
	x, y = lineOf(t, m, "overview")
	mouseAt(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if m.pane.mode != paneOverview || m.dragging {
		t.Fatalf("mode = %v, dragging = %v; want the overview", m.pane.mode, m.dragging)
	}
}

type fakeLayout struct {
	saved  []int
	narrow []bool
	scopes []string
}

func (f *fakeLayout) SavePreviewHeight(h int, narrow bool) error {
	f.saved = append(f.saved, h)
	f.narrow = append(f.narrow, narrow)
	return nil
}

func (f *fakeLayout) SaveScope(kind, value string) error {
	f.scopes = append(f.scopes, kind+"="+value)
	return nil
}

func TestDragPane(t *testing.T) {
	lay := &fakeLayout{}
	set := testSettings()
	set.Layout = lay
	m := New(fixture(), &fakeRunner{}, &fakeClaude{}, keymap.Default(), nil, set)
	m.Update(tea.WindowSizeMsg{Width: 130, Height: 34})
	run(m, m.Init())

	_, y := lineOf(t, m, "╭")
	mouseAt(m, tea.MouseClickMsg{X: 60, Y: y, Button: tea.MouseLeft})
	mouseAt(m, tea.MouseMotionMsg{X: 60, Y: y - 4, Button: tea.MouseLeft})
	mouseAt(m, tea.MouseReleaseMsg{X: 60, Y: y - 4, Button: tea.MouseLeft})
	if m.pane.height != 14 || len(lay.saved) != 1 || lay.saved[0] != 14 {
		t.Fatalf("height = %d, saved = %v; want 14 kept", m.pane.height, lay.saved)
	}
	if _, top := lineOf(t, m, "╭"); top != y-4 {
		t.Fatalf("the pane's top is on line %d, want %d", top, y-4)
	}
	// The list keeps minListLines however far it is dragged.
	mouseAt(m, tea.MouseClickMsg{X: 60, Y: y - 4, Button: tea.MouseLeft})
	mouseAt(m, tea.MouseMotionMsg{X: 60, Y: 0, Button: tea.MouseLeft})
	mouseAt(m, tea.MouseReleaseMsg{X: 60, Y: 0, Button: tea.MouseLeft})
	if l := m.layout(); l.list != minListLines {
		t.Fatalf("layout = %+v; dragged to the top, the list keeps %d lines, want %d", l, l.list, minListLines)
	}

	press(m, "-")
	if got := lay.saved[len(lay.saved)-1]; got != m.pane.height {
		t.Fatalf("saved %d after -, height is %d", got, m.pane.height)
	}
}

func TestPaneOnShortScreen(t *testing.T) {
	// On a screen too short for the list to keep minListLines and the pane
	// its fewest lines, the list keeps a third, and the pane stays shown
	// however far it is dragged.
	set := testSettings()
	set.Layout = &fakeLayout{}
	m := New(fixture(), &fakeRunner{}, &fakeClaude{}, keymap.Default(), nil, set)
	m.Update(tea.WindowSizeMsg{Width: 130, Height: 16})
	run(m, m.Init())

	_, y := lineOf(t, m, "╭")
	mouseAt(m, tea.MouseClickMsg{X: 60, Y: y, Button: tea.MouseLeft})
	mouseAt(m, tea.MouseMotionMsg{X: 60, Y: 0, Button: tea.MouseLeft})
	mouseAt(m, tea.MouseReleaseMsg{X: 60, Y: 0, Button: tea.MouseLeft})
	l := m.layout()
	if l.pane-2 < minPaneHeight {
		t.Fatalf("layout = %+v; the pane shows fewer than %d lines", l, minPaneHeight)
	}
	if rest := l.list + l.pane; l.list != rest/3 {
		t.Fatalf("layout = %+v; the list keeps %d lines, want a third of %d", l, l.list, rest)
	}
}

func TestPaneOpensAtDefaultHeight(t *testing.T) {
	// With the pane hidden at start and no height kept, opening it takes
	// the default height the app passes.
	set := testSettings()
	set.PreviewHeight, set.PaneHeight, set.DefaultPaneHeight = 0, 0, 9
	m := New(fixture(), &fakeRunner{}, &fakeClaude{}, keymap.Default(), nil, set)
	m.Update(tea.WindowSizeMsg{Width: 130, Height: 34})
	run(m, m.Init())
	if m.pane.on {
		t.Fatal("the pane is shown at start")
	}
	press(m, "p")
	if !m.pane.on || m.pane.height != 9 {
		t.Fatalf("on = %v, height = %d; want shown at 9", m.pane.on, m.pane.height)
	}
}

func TestWheel(t *testing.T) {
	m := start(t, fixture(), keymap.Default())
	sel := m.tab().sel
	mouseAt(m, tea.MouseWheelMsg{X: 10, Y: 3, Button: tea.MouseWheelDown})
	if m.tab().sel != sel+1 {
		t.Fatalf("sel = %d, want %d", m.tab().sel, sel+1)
	}
	mouseAt(m, tea.MouseWheelMsg{X: 10, Y: 3, Button: tea.MouseWheelUp})
	_, y := lineOf(t, m, "╭")
	mouseAt(m, tea.MouseWheelMsg{X: 10, Y: y + 2, Button: tea.MouseWheelDown})
	if m.tab().sel != sel || m.pane.scroll != wheelLines {
		t.Fatalf("sel = %d, pane scroll = %d; want %d, %d", m.tab().sel, m.pane.scroll, sel, wheelLines)
	}
}

// A popup takes the mouse before what is behind it: the wheel and a click
// in it act on it, and a click outside closes it without reaching the
// screen.
func TestMouseInAPopup(t *testing.T) {
	m := start(t, fixture(), keymap.Default())
	press(m, "S")
	sel := m.tab().sel
	mouseAt(m, tea.MouseWheelMsg{X: 60, Y: 3, Button: tea.MouseWheelDown})
	if m.tab().sel != sel || m.picker == nil || m.picker.sel != 1 {
		t.Fatalf("the wheel moved the list (sel %d, want %d) or not the popup: %+v", m.tab().sel, sel, m.picker)
	}
	x, y := lineOf(t, m, "3 involved")
	mouseAt(m, tea.MouseClickMsg{X: x + 2, Y: y, Button: tea.MouseLeft})
	if m.cur != 0 || m.picker != nil {
		t.Fatalf("tab = %d, picker = %v; want the click outside to close the popup only", m.cur, m.picker)
	}

	// Two clicks on a rule select what it matches, as enter does.
	press(m, "S")
	x, y = lineOf(t, m, "octo bumps")
	clickTwice(m, x, y)
	if m.picker != nil || len(m.selected) != 1 || m.selected[key("acme", "api", 30)] != byHand {
		t.Fatalf("two clicks on a rule did not select what it matches: %v", m.selected)
	}
}

// Two clicks on a notification go to its pull request.
func TestClickANotification(t *testing.T) {
	m := start(t, fixture(), keymap.Default())
	m.pushNote("✓", "merged 1", []noteItem{{key: key("acme", "api", 30), text: "merged (merge commit)", result: runner.Merged}})
	m.openNotes()
	x, y := lineOf(t, m, "merged (merge commit)")
	clickTwice(m, x, y)
	if p, _, _ := m.currentPR(); m.notesAt != nil || p.Key != key("acme", "api", 30) {
		t.Fatalf("notifications %v, cursor on %v; want acme/api#30", m.notesAt, p.Key)
	}
}

// Only the button that confirms writes, on its second click (ADR-133):
// clicks elsewhere in the popup that confirms a merge do not start it, and
// one outside cancels it.
func TestClicksOffTheButtonDoNotConfirm(t *testing.T) {
	m, r := startWith(t, fixture(), keymap.Default())
	press(m, "M")
	if screen(m); m.bulk == nil || m.popupAt.h == 0 {
		t.Fatal("M did not open the merge popup")
	}
	for y := range m.popupAt.h {
		clickTwice(m, m.popupAt.x+m.popupAt.w/2, m.popupAt.y+y)
	}
	if m.bulk == nil || len(r.kinds) != 0 {
		t.Fatalf("clicks in the popup started %v", r.kinds)
	}
	mouseAt(m, tea.MouseClickMsg{X: 0, Y: m.popupAt.y, Button: tea.MouseLeft})
	if m.bulk != nil || len(r.kinds) != 0 {
		t.Fatalf("a click outside did not cancel the merge: bulk %v, started %v", m.bulk, r.kinds)
	}
}

// The button that confirms writes on its second click, as a link opens on
// its second (ADR-133). One click only makes it wait, and says so; a key,
// another click or the end of the wait lets it go.
func TestConfirmButtonWaitsForASecondClick(t *testing.T) {
	m, r := startWith(t, fixture(), keymap.Default())
	clock := m.set.Now()
	m.set.Now = func() time.Time { return clock }
	press(m, "A")
	if m.bulk == nil {
		t.Fatal("A did not open the approve popup")
	}
	button := func() (x, y int) {
		t.Helper()
		x, y = lineOf(t, m, "[ approve ]")
		return x + 2, y
	}
	click := func(x, y int) {
		t.Helper()
		mouseAt(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	}

	// One click makes it wait, and writes nothing.
	x, y := button()
	click(x, y)
	if len(r.kinds) != 0 {
		t.Fatalf("one click started %v", r.kinds)
	}
	if l := strings.Split(screen(m), "\n")[y]; !strings.Contains(l, "[ click again to approve ]") {
		t.Fatalf("the button does not say it waits:\n%s", l)
	}

	// A key lets it go: the next click waits again.
	press(m, "j")
	click(x, y)
	if len(r.kinds) != 0 {
		t.Fatalf("a click after a key started %v", r.kinds)
	}

	// So does a click elsewhere.
	click(m.popupAt.x+m.popupAt.w/2, m.popupAt.y+1)
	click(x, y)
	if len(r.kinds) != 0 {
		t.Fatalf("a click after another click started %v", r.kinds)
	}

	// Cancel is where it was before the button waited: a click there,
	// meant to cancel, must not confirm once the button says it waits.
	cx, cy := lineOf(t, m, "[ cancel ]")

	// And the end of the wait.
	clock = clock.Add(armedFor)
	mouseAt(m, disarmMsg{})
	if l := strings.Split(screen(m), "\n")[y]; !strings.Contains(l, "[ approve ]") {
		t.Fatalf("the button is not back after the wait:\n%s", l)
	}
	click(x, y)
	if len(r.kinds) != 0 {
		t.Fatalf("a click after the wait started %v", r.kinds)
	}

	// While it waits, a click on cancel cancels: the button that confirms
	// grows as it waits, and never over cancel.
	click(cx+2, cy)
	if m.bulk != nil || len(r.kinds) != 0 {
		t.Fatalf("a click on cancel while the button waits: bulk %v, started %v", m.bulk, r.kinds)
	}

	// A second click while it waits confirms, as y does.
	press(m, "A")
	x, y = button()
	click(x, y)
	click(x, y)
	if m.bulk != nil || len(r.reviews) != 1 || r.reviews[0].Event != model.EventApprove {
		t.Fatalf("a second click did not approve: bulk %v, reviews %v", m.bulk, r.reviews)
	}
}

// On a narrow screen the box cuts the button that says it waits, and a
// click past the box's edge, on the same line, cancels: it never confirms.
func TestClickPastACutButtonDoesNotConfirm(t *testing.T) {
	m, r := startWith(t, fixture(), keymap.Default())
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 40})
	press(m, "A")
	x, y := lineOf(t, m, "[ approve ]")
	mouseAt(m, tea.MouseClickMsg{X: x + 2, Y: y, Button: tea.MouseLeft})
	if l := strings.Split(screen(m), "\n")[y]; strings.Contains(l, "[ click again to approve ]") {
		t.Fatalf("the waiting button is not cut at 40 columns, so this tests nothing:\n%s", l)
	}
	mouseAt(m, tea.MouseClickMsg{X: m.popupAt.x + m.popupAt.w, Y: y, Button: tea.MouseLeft})
	if len(r.kinds) != 0 || len(r.reviews) != 0 {
		t.Fatalf("a click past the box confirmed: reviews %v", r.reviews)
	}
}

// The button that closes the popup closes it on one click, as esc does:
// it writes nothing.
func TestCancelButtonCloses(t *testing.T) {
	m, r := startWith(t, fixture(), keymap.Default())
	press(m, "M")
	x, y := lineOf(t, m, "[ cancel ]")
	mouseAt(m, tea.MouseClickMsg{X: x + 2, Y: y, Button: tea.MouseLeft})
	if m.bulk != nil || len(r.kinds) != 0 {
		t.Fatalf("the cancel button did not close the popup: bulk %v, started %v", m.bulk, r.kinds)
	}
}

// While the comment of a close has the focus the popup asks nothing, so it
// shows no buttons.
func TestNoButtonsWhileWritingAClose(t *testing.T) {
	m, _ := startWith(t, fixture(), keymap.Default())
	press(m, "enter")
	for i, it := range m.menuItems() {
		if it.action == "close" {
			m.menu.sel = i
		}
	}
	press(m, "enter", "i")
	if s := screen(m); strings.Contains(s, "[ close ]") || m.bulk.buttonsAt >= 0 {
		t.Fatalf("buttons while the comment has the focus:\n%s", s)
	}
}

// The text being written takes no mouse, so a click does not throw it
// away.
func TestMouseLeavesTheTextAlone(t *testing.T) {
	m := start(t, fixture(), keymap.Default())
	press(m, "c")
	if m.compose == nil {
		t.Fatal("c did not open the comment")
	}
	mouseAt(m, tea.MouseClickMsg{X: 0, Y: 1, Button: tea.MouseLeft})
	mouseAt(m, tea.MouseWheelMsg{X: 0, Y: 1, Button: tea.MouseWheelDown})
	if m.compose == nil {
		t.Fatal("a click outside the comment closed it")
	}
}

// A click outside the claude popup closes it, and the conversation stays.
func TestClickClosesTriage(t *testing.T) {
	m, _ := startTriage(t, `{"reply":"Nothing to do.","actions":[]}`)
	if !m.triage.open {
		t.Fatal("the claude popup is not open")
	}
	if screen(m); m.popupAt.h == 0 {
		t.Fatal("the claude popup was not drawn")
	}
	mouseAt(m, tea.MouseClickMsg{X: 0, Y: m.popupAt.y, Button: tea.MouseLeft})
	if m.triage.open || len(m.triage.turns) != 1 {
		t.Fatalf("open %v, turns %d", m.triage.open, len(m.triage.turns))
	}
}

func TestClickOpensInTheBrowser(t *testing.T) {
	f := fixture()
	m := start(t, f, keymap.Default())
	m.set.Host = "github.example.com"
	click := func(s string) {
		t.Helper()
		x, y := lineOf(t, m, s)
		clickTwice(m, x+1, y)
	}
	click("@me")
	unfoldBots(m)
	click("api#30")
	click("renovate")
	click("alice")
	want := []string{"https://github.example.com/me", "https://github.example.com/acme/api/pull/30", "https://github.example.com/apps/renovate", "https://github.example.com/alice"}
	if strings.Join(f.browsed, " ") != strings.Join(want, " ") {
		t.Fatalf("browsed %q, want %q", f.browsed, want)
	}
	if m.menu != nil || m.claudeOpen {
		t.Fatal("a click on a link opened the pull request")
	}
}

func TestClickOnALinkWaitsForASecond(t *testing.T) {
	f := fixture()
	m := start(t, f, keymap.Default())
	clock := m.set.Now()
	m.set.Now = func() time.Time { return clock }
	x, y := lineOf(t, m, "alice")
	click := func(x, y int) {
		t.Helper()
		mouseAt(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	}

	// One click shows "open?" over the link and opens nothing.
	click(x+1, y)
	if len(f.browsed) != 0 {
		t.Fatalf("one click opened %q", f.browsed)
	}
	if l := strings.Split(screen(m), "\n")[y]; !strings.Contains(l, "open?") || strings.Contains(l, "alice") {
		t.Fatalf("the link does not wait for a second click:\n%s", l)
	}
	// It keeps the background of the row it is on, the cursor's here.
	raw, _ := m.render()
	if want := m.st.peach.Bold(true).Background(m.st.sel.GetBackground()).Underline(true).Render("open?"); !strings.Contains(strings.Split(raw, "\n")[y], want) {
		t.Fatalf("%q is not drawn on the row's background:\n%q", "open", strings.Split(raw, "\n")[y])
	}

	// The wait ends, and the link is drawn again; a click then waits anew.
	clock = clock.Add(armedFor)
	mouseAt(m, disarmMsg{})
	if l := strings.Split(screen(m), "\n")[y]; !strings.Contains(l, "alice") {
		t.Fatalf("the link is not back after the wait:\n%s", l)
	}
	click(x+1, y)
	if len(f.browsed) != 0 {
		t.Fatalf("a click after the wait opened %q", f.browsed)
	}

	// A key press lets go of the link too.
	press(m, "j", "k")
	click(x+1, y)
	if len(f.browsed) != 0 {
		t.Fatalf("a click after a key opened %q", f.browsed)
	}

	// So does a click elsewhere: the title of the row is no link.
	tx, ty := lineOf(t, m, "Add retries")
	click(tx, ty)
	click(x+1, y)
	if len(f.browsed) != 0 {
		t.Fatalf("a click after one elsewhere opened %q", f.browsed)
	}

	// A second click in time opens the page, anywhere on the link.
	clock = clock.Add(armedFor - time.Millisecond)
	click(x+3, y)
	if want := "https://github.com/alice"; strings.Join(f.browsed, " ") != want {
		t.Fatalf("browsed %q, want %q", f.browsed, want)
	}
	if m.armed != nil {
		t.Fatal("the link still waits after it opened")
	}
}

// The menu of enter takes the mouse: the wheel moves its cursor, a click
// on an item puts the cursor there and a second click runs it, and a click
// outside it closes it.
func TestMouseInTheMenu(t *testing.T) {
	f := fixture()
	m := start(t, f, keymap.Default())
	press(m, "enter")
	mouseAt(m, tea.MouseWheelMsg{X: 60, Y: 8, Button: tea.MouseWheelDown})
	if m.menu == nil || m.menu.sel != 1 {
		t.Fatalf("the wheel did not move the menu's cursor: %+v", m.menu)
	}
	x, y := lineOf(t, m, "comment on its conversation")
	mouseAt(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if m.menu == nil || m.compose != nil || m.menuItems()[m.menu.sel].action != "comment" {
		t.Fatalf("one click did not only put the cursor on comment: menu %+v, compose %v", m.menu, m.compose)
	}
	// A click on the item the cursor was put on by keys only picks it.
	x, y = lineOf(t, m, "open it on github.com")
	press(m, "k", "k")
	mouseAt(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if len(f.browsed) != 0 || m.menu == nil {
		t.Fatalf("one click ran browse: browsed %q", f.browsed)
	}
	mouseAt(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if len(f.browsed) != 1 || m.menu != nil {
		t.Fatalf("a second click did not run browse: browsed %q, menu %+v", f.browsed, m.menu)
	}

	press(m, "enter")
	mouseAt(m, tea.MouseClickMsg{X: 1, Y: 8, Button: tea.MouseLeft})
	if m.menu != nil {
		t.Fatal("a click outside the menu did not close it")
	}
	if m.cur != 0 {
		t.Fatalf("the click outside the menu went through to the screen: tab %d", m.cur)
	}
}

// What scrolls into the menu is clicked where it is drawn.
func TestClickInTheScrolledMenu(t *testing.T) {
	m := start(t, fixture(), keymap.Default())
	m.Update(tea.WindowSizeMsg{Width: 130, Height: 14})
	press(m, "enter")
	for range 10 {
		mouseAt(m, tea.MouseWheelMsg{X: 60, Y: 6, Button: tea.MouseWheelDown})
	}
	x, y := lineOf(t, m, "hide it from this tab")
	clickTwice(m, x, y)
	if m.menu != nil || !m.tab().hidden[key("acme", "api", 12)] {
		t.Fatalf("two clicks on hide did not hide acme/api#12: menu %+v", m.menu)
	}
}

// Marking done in the inbox writes to GitHub, which a click does not do.
func TestClickDoesNotMarkDone(t *testing.T) {
	f := fixture()
	m := start(t, f, keymap.Default())
	press(m, "4", "enter")
	x, y := lineOf(t, m, "mark it done on GitHub")
	clickTwice(m, x, y)
	if len(f.done) != 0 || m.menu == nil {
		t.Fatalf("clicks marked %q done, menu %+v", f.done, m.menu)
	}
	if s := screen(m); !strings.Contains(s, "a click does not mark done") {
		t.Fatalf("the refusal is not said:\n%s", s)
	}
	press(m, "d")
	if len(f.done) != 1 {
		t.Fatalf("d in the menu did not mark it done: %q", f.done)
	}
}

// In the popup of a close, a second click on the check changes it and a
// click on the text box puts the focus in it; then the box takes no
// mouse input.
func TestCloseMouse(t *testing.T) {
	m := start(t, fixture(), keymap.Default())
	press(m, "enter")
	for i, it := range m.menuItems() {
		if it.action == "close" {
			m.menu.sel = i
		}
	}
	press(m, "enter")
	m.render()
	f := m.bulk.close
	x, check, box := m.popupAt.x+4, m.popupAt.y+f.checkAt, m.popupAt.y+f.at
	mouseAt(m, tea.MouseClickMsg{X: x, Y: check, Button: tea.MouseLeft})
	if f.del {
		t.Fatal("one click changed the check")
	}
	mouseAt(m, tea.MouseClickMsg{X: x, Y: check, Button: tea.MouseLeft})
	if !f.del {
		t.Fatal("a second click did not change the check")
	}
	mouseAt(m, tea.MouseClickMsg{X: x, Y: box, Button: tea.MouseLeft})
	if !f.editing {
		t.Fatal("a click on the text box did not put the focus in it")
	}
	clickTwice(m, x, check)
	clickTwice(m, 0, 0)
	if !f.del || m.bulk == nil {
		t.Error("the mouse acted while the text box had the focus")
	}
}

// The CI column's mark opens the checks of its pull request.
func TestClickCIMark(t *testing.T) {
	f := fixture()
	m := start(t, f, keymap.Default())
	cx, _ := lineOf(t, m, "CI  MERGE")
	_, y := lineOf(t, m, "Add retries")
	clickTwice(m, cx, y)
	if want := "https://github.com/acme/api/pull/12/checks"; strings.Join(f.browsed, " ") != want {
		t.Fatalf("browsed %q, want %q", f.browsed, want)
	}
}

// The count of the events not seen in the header opens them on a click.
func TestClickEventsCount(t *testing.T) {
	m := start(t, fixture(), keymap.Default())
	m.pushNote("✓", "merged 1", []noteItem{{key: key("acme", "api", 30), text: "merged (merge commit)", result: runner.Merged}})
	x, y := lineOf(t, m, "✦1")
	if y != 0 {
		t.Fatalf("the count is on line %d, want the header", y)
	}
	mouseAt(m, tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	if m.notesAt == nil {
		t.Fatalf("a click on the count did not open the events:\n%s", screen(m))
	}
}
