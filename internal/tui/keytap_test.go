package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/babarot/gh-desk/internal/tui/keymap"
)

// Every key the default keymap names, and the named keys a config file
// may set, can be pressed from its name, so a tap on the key line presses
// what it tells.
func TestKeyPressFromItsName(t *testing.T) {
	var ks []string
	for _, d := range keymap.Defaults {
		ks = append(ks, d.Keys...)
	}
	ks = append(ks, "insert", "delete", "f1", "f12", "ctrl+a", "alt+x", "shift+up", "ctrl+shift+left", "Z", "@")
	for _, k := range ks {
		if got := keyPress(k).String(); got != k {
			t.Errorf("%q is pressed as %q", k, got)
		}
	}
}

// tapHint taps the part of the key line that holds text.
func tapHint(t *testing.T, m *Model, text string) {
	t.Helper()
	lines := strings.Split(screen(m), "\n")
	l := lines[len(lines)-1]
	i := strings.Index(l, text)
	if i < 0 {
		t.Fatalf("the key line has no %q: %q", text, l)
	}
	x := len([]rune(l[:i]))
	mouseAt(m, tea.MouseClickMsg{X: x, Y: m.height - 1, Button: tea.MouseLeft})
}

// A tap on a part of the key line presses its key, on the list and in a
// popup, where it is no click outside the popup.
func TestKeyLineTapPressesTheKey(t *testing.T) {
	m := start(t, fixture(), keymap.Default())
	m.Update(tea.WindowSizeMsg{Width: 52, Height: 40})
	tapHint(t, m, "enter actions")
	if m.menu == nil {
		t.Fatalf("a tap on enter did not open the menu:\n%s", screen(m))
	}
	tapHint(t, m, "esc close")
	if m.menu != nil {
		t.Fatalf("a tap on esc did not close the menu:\n%s", screen(m))
	}
	tapHint(t, m, "? keys")
	if !m.help {
		t.Fatalf("a tap on ? did not open the keys:\n%s", screen(m))
	}
}

// A tap on the key that confirms a write waits for a second, as the
// button does.
func TestKeyLineTapConfirmsOnTheSecond(t *testing.T) {
	m, r := startWith(t, fixture(), keymap.Default())
	m.Update(tea.WindowSizeMsg{Width: 52, Height: 40})
	press(m, "A")
	tapHint(t, m, "y yes")
	if len(r.reviews) != 0 || m.bulk == nil {
		t.Fatalf("one tap on y wrote: reviews %v", r.reviews)
	}
	if !strings.Contains(screen(m), "again") {
		t.Fatalf("the button does not say it waits:\n%s", screen(m))
	}
	tapHint(t, m, "y yes")
	if m.bulk != nil {
		t.Fatalf("a second tap on y did not confirm:\n%s", screen(m))
	}
}

// A tap on d in the inbox does not mark done on GitHub, which has no
// popup to confirm it: it says to press the key, as the menu does.
func TestKeyLineTapDoesNotMarkDone(t *testing.T) {
	m := start(t, fixture(), keymap.Default())
	m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
	press(m, "4")
	if !m.tab().inbox {
		t.Fatalf("tab 4 is not the inbox")
	}
	before := len(m.rows(m.tab()))
	tapHint(t, m, "d hide")
	if s := screen(m); !strings.Contains(s, "a tap does not mark done") || len(m.rows(m.tab())) != before {
		t.Fatalf("a tap on d did not refuse:\n%s", s)
	}
}
