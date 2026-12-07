// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/mattn/go-runewidth"
)

// The footer has room for only the most used keys, so m opens a menu of
// every action, drawn over the list. Move to one and press enter, or press
// its key, as you could without the menu.

// menuItem is an action in the menu: the key that does it, and what it does.
type menuItem struct{ key, desc string }

var menuItems = []menuItem{
	{"enter", "open the file, or go into the folder"},
	{"o", "open what's under the cursor in the browser"},
	{"s", "serve this folder"},
	{"x", "stop serving"},
	{"b", "open the served site's home page"},
	{"/", "filter by name"},
	{"y", "copy the URL"},
	{"Y", "copy its network address"},
	{"Q", "show the network address as a QR code"},
	{"L", "request log"},
	{"~", "go to your home folder"},
	{"a", "show or hide hidden files"},
	{"r", "refresh"},
	{"c", "switch colours"},
	{"w", "what's new"},
	{"?", "help: every key"},
	{"q", "quit"},
}

// menuState is the open menu: the item under the cursor, and the first
// one shown when they don't all fit.
type menuState struct{ cur, top int }

// handleMenuKey handles a key while the menu is open.
func (m model) handleMenuKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	mn := *m.menu // copy: the model is a value, so don't share the pointer's target
	switch k := msg.String(); k {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "m":
		m.menu = nil
		return m, nil
	case "up", "k":
		mn.cur--
	case "down", "j":
		mn.cur++
	case "home", "g":
		mn.cur = 0
	case "end", "G":
		mn.cur = len(menuItems) - 1
	case "enter":
		return m.runMenuItem(menuItems[mn.cur].key)
	default:
		for _, it := range menuItems {
			if it.key == k {
				return m.runMenuItem(k)
			}
		}
		return m, nil // not an action: the menu stays open
	}
	mn.cur = max(0, min(mn.cur, len(menuItems)-1))
	rows := m.menuRows()
	if mn.cur < mn.top {
		mn.top = mn.cur
	}
	if mn.cur >= mn.top+rows {
		mn.top = mn.cur - rows + 1
	}
	m.menu = &mn
	return m, nil
}

// runMenuItem closes the menu and does what key does.
func (m model) runMenuItem(key string) (tea.Model, tea.Cmd) {
	m.menu = nil
	msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)}
	if key == "enter" {
		msg = tea.KeyMsg{Type: tea.KeyEnter}
	}
	return m.handleKey(msg)
}

// menuRows is how many items fit in the menu: the list's rows, less the
// menu's top and bottom edges.
func (m model) menuRows() int { return max(1, m.listRows()-2) }

// drawMenu draws the menu over lines, the screen, centred over the list.
func (m model) drawMenu(lines []string) []string {
	t := m.theme
	keyW := 0
	descW := 0
	for _, it := range menuItems {
		keyW = max(keyW, runewidth.StringWidth(it.key))
		descW = max(descW, runewidth.StringWidth(it.desc))
	}
	inner := min(keyW+2+descW+2, m.width-4) // the frame takes 2 cells a side
	boxW := inner + 2
	x := max(0, (m.width-boxW)/2)
	rows := m.menuRows()
	mn := m.menu

	frame := t.Bar.Render(" ")
	var box []string
	box = append(box, render(t.Bar, boxW, seg{" Menu", t.BarAccent.Bold(true)}, seg{" · every action", t.BarDim}))
	for i := mn.top; i < mn.top+rows && i < len(menuItems); i++ {
		it := menuItems[i]
		base, mark := t.Body, " "
		if i == mn.cur {
			base, mark = t.Selected, "▶" // the mark shows it without colours too
		}
		box = append(box, frame+render(base, inner,
			seg{mark + it.key + strings.Repeat(" ", keyW-runewidth.StringWidth(it.key)) + "  ", t.Label},
			seg{it.desc, lipgloss.NewStyle()})+frame)
	}
	hint := []seg{{" ", lipgloss.NewStyle()}, {"↑↓", t.BarAccent}, {" enter", t.BarAccent}, {" or a key", t.BarDim}, {"  esc", t.BarAccent}, {" closes", t.BarDim}}
	if len(menuItems) > rows {
		hint = append(hint, seg{fmt.Sprintf("  %d–%d of %d", mn.top+1, min(len(menuItems), mn.top+rows), len(menuItems)), t.BarDim})
	}
	box = append(box, render(t.Bar, boxW, hint...))

	// Over the list, which starts below the title, location and headings;
	// never over the footer.
	out := slices.Clone(lines)
	for i, b := range box {
		y := 3 + i
		if y >= len(out)-1 {
			break
		}
		out[y] = ansi.Truncate(out[y], x, "") + "\x1b[0m" + b + ansi.TruncateLeft(out[y], x+boxW, "")
	}
	return out
}
