package tui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/babarot/gh-desk/internal/tui/keymap"
)

// On a screen too narrow for anything, the screen is still drawn: a value
// of the preview's facts, cut to what is left beside its key, left nothing
// to cut by and was cut forever, taking all the memory there was.
func TestDrawsOnANarrowScreen(t *testing.T) {
	for _, keys := range [][]string{nil, {"enter"}, {"A"}, {"?"}, {"R"}} {
		for _, w := range []int{1, 4, 8, 12, 14, 16} {
			drawsOn(t, w, keys)
		}
	}
}

// drawsOn draws the screen w wide after keys, and stops the whole test
// binary if the drawing does not end.
func drawsOn(t *testing.T, w int, keys []string) {
	t.Helper()
	m, _ := startWith(t, fixture(), keymap.Default())
	m.Update(tea.WindowSizeMsg{Width: w, Height: 34})
	press(m, keys...)
	done := make(chan struct{})
	go func() {
		m.render()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		// A loop that does not end takes the memory with it: stop the
		// whole test binary, not only this test.
		panic(fmt.Sprintf("drawing a screen %d wide after %v did not end", w, keys))
	}
}

// A pane's top edge is no wider than the screen. At the widths of a phone
// the keys at its right ran past the edge, and the terminal wrapped the
// line, moving every line under it.
func TestPaneEdgeFitsTheScreen(t *testing.T) {
	for _, keys := range [][]string{nil, {"i"}, {"L"}} {
		for w := 20; w <= 120; w++ {
			m, _ := startWith(t, fixture(), keymap.Default())
			m.Update(tea.WindowSizeMsg{Width: w, Height: 34})
			press(m, keys...)
			for l := range strings.SplitSeq(screen(m), "\n") {
				if strings.HasPrefix(l, "╭") && lipgloss.Width(l) > w {
					t.Fatalf("after %v on a screen %d wide, a pane's edge is %d wide:\n%s", keys, w, lipgloss.Width(l), l)
				}
			}
		}
	}
}

// On a screen too narrow for the preview's keys, its edge keeps the name of
// the pull request, the first of what it says at its right, and a click
// on it still opens the page.
func TestPaneEdgeKeepsTheNameFirst(t *testing.T) {
	f := fixture()
	m, _ := startWith(t, f, keymap.Default())
	m.Update(tea.WindowSizeMsg{Width: 40, Height: 34})
	x, y := lineOf(t, m, "acme/api#12")
	edge := strings.Split(screen(m), "\n")[y]
	if !strings.HasPrefix(edge, "╭") || strings.Contains(edge, "J/K") {
		t.Fatalf("want the name alone at the right of the pane's edge, got:\n%s", edge)
	}
	clickTwice(m, x+1, y)
	if want := "https://github.com/acme/api/pull/12"; strings.Join(f.browsed, " ") != want {
		t.Fatalf("browsed %q, want %q", f.browsed, want)
	}
}
