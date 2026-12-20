package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// tapKey takes a tap on a part of the key line: it presses the key the
// part tells, as the keyboard would. What a click would not do, it does
// not do either: marking done on GitHub, which has no popup to confirm
// it, is refused as the menu refuses it (ADR-012, ADR-053), and the key
// that confirms a write waits for a second tap, as the button does
// (ADR-133).
func (m *Model) tapKey(k string) tea.Cmd {
	if p, ok := m.openPopup(); ok {
		if q := p.question; q != nil && m.bulk != nil && m.keys.Matches("confirm", k) {
			return m.tapConfirm(q)
		}
	} else if why := m.tapRefused(k); why != "" {
		m.refuse(why)
		return nil
	}
	msg := keyPress(k)
	if msg.String() != k {
		// A key the line names that cannot be pressed from its name.
		return nil
	}
	return m.key(msg)
}

// tapRefused is why a tap on key k on the list does not press it: a key
// that writes to GitHub with no popup to confirm it. "" for none.
func (m *Model) tapRefused(k string) string {
	switch {
	case m.keys.Matches("hide", k) && m.tab().inbox && !m.typingChat() && !m.filtering:
		return m.keys.Help("hide") + ": press " + m.firstKey("hide") + ", as a tap does not mark done on GitHub"
	case m.keys.Matches("retry", k) && m.retry != nil && m.retry.open == nil && !m.typingChat() && !m.filtering:
		return m.keys.Help("retry") + ": press " + m.firstKey("retry") + ", as a tap does not mark done on GitHub"
	}
	return ""
}

// tapConfirm is a tap on the key that confirms the write the confirm
// popup asks: the first makes its button wait, and a second while it
// waits confirms, as two clicks on the button do.
func (m *Model) tapConfirm(q *popupQuestion) tea.Cmd {
	b := m.bulk
	now := m.set.Now()
	if now.Before(b.yesUntil) {
		b.yesUntil = now
		return q.confirm()
	}
	b.yesUntil = now.Add(armedFor)
	return m.after(armedFor, disarmMsg{})
}

// keyPress is the key named k, as the keymap names keys, pressed.
func keyPress(k string) tea.KeyPressMsg {
	named := map[string]rune{
		"enter": tea.KeyEnter, "esc": tea.KeyEscape, "tab": tea.KeyTab, "space": tea.KeySpace,
		"backspace": tea.KeyBackspace, "up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft,
		"right": tea.KeyRight, "home": tea.KeyHome, "end": tea.KeyEnd, "pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown,
		"insert": tea.KeyInsert, "delete": tea.KeyDelete,
	}
	for i := range 12 {
		named[fmt.Sprintf("f%d", i+1)] = tea.KeyF1 + rune(i)
	}
	var mod tea.KeyMod
	rest := k
	for {
		switch {
		case strings.HasPrefix(rest, "ctrl+"):
			mod |= tea.ModCtrl
			rest = rest[len("ctrl+"):]
			continue
		case strings.HasPrefix(rest, "alt+"):
			mod |= tea.ModAlt
			rest = rest[len("alt+"):]
			continue
		case strings.HasPrefix(rest, "shift+"):
			mod |= tea.ModShift
			rest = rest[len("shift+"):]
			continue
		}
		break
	}
	if c, ok := named[rest]; ok {
		msg := tea.KeyPressMsg{Code: c, Mod: mod}
		if c == tea.KeySpace && mod == 0 {
			msg.Text = " "
		}
		return msg
	}
	rs := []rune(rest)
	if len(rs) != 1 {
		return tea.KeyPressMsg{}
	}
	if mod == 0 {
		return tea.KeyPressMsg{Code: rs[0], Text: rest}
	}
	return tea.KeyPressMsg{Code: rs[0], Mod: mod}
}
