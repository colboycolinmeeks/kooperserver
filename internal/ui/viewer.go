// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"

	"github.com/colboycolinmeeks/kooperserver/internal/version"
)

// textView is a scrollable page of text shown over the list: the help
// screen (?) and What's new (w). Text in {braces} is highlighted.
type textView struct {
	title string
	lines []string
	top   int // first line shown
}

// viewerRows is how many lines of text fit between the title and footer.
func (m model) viewerRows() int { return max(1, m.height-2) }

// viewerLines are the viewer's lines wrapped to the window, so that none
// is cut off.
func (m model) viewerLines() []string {
	var out []string
	for _, l := range m.viewer.lines {
		out = append(out, wrapLine(l, m.width-1)...) // the view adds a space in front
	}
	return out
}

// wrapLine wraps s at spaces to lines of at most width cells, not
// counting {braces}. Continuation lines are indented as far as the text of
// s, past a bullet ("  • ") if it has one. A highlight that runs over a
// break is closed at the end of the line and opened again on the next. A
// word too long for a line is left whole, and is cut off when drawn.
func wrapLine(s string, width int) []string {
	visible := func(s string) int {
		return runewidth.StringWidth(strings.NewReplacer("{", "", "}", "").Replace(s))
	}
	if visible(s) <= width {
		return []string{s}
	}
	body := strings.TrimLeft(s, " ")
	indent := strings.Repeat(" ", len(s)-len(body))
	hang := indent
	if strings.HasPrefix(body, "• ") {
		hang += "  "
	}
	var out []string
	line, open := indent, false // open: inside a highlight at the end of line
	empty := true
	for _, word := range strings.Fields(body) {
		if !empty && visible(line)+1+visible(word) > width {
			if open {
				line += "}"
			}
			out = append(out, line)
			line, empty = hang, true
			if open {
				line += "{"
			}
		}
		if !empty {
			line += " "
		}
		line += word
		empty = false
		open = strings.Count(line, "{") > strings.Count(line, "}")
	}
	return append(out, line)
}

func (m model) handleViewerKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	v := *m.viewer // copy: the model is a value, so don't share the pointer's target
	page := m.viewerRows()
	total := len(m.viewerLines())
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "q", "enter", "?", "w":
		m.viewer = nil
		return m, nil
	case "up", "k":
		v.top--
	case "down", "j":
		v.top++
	case "pgup", "ctrl+u", "b":
		v.top -= page
	case "pgdown", "ctrl+d", " ":
		v.top += page
	case "home", "g":
		v.top = 0
	case "end", "G":
		v.top = total
	}
	v.top = max(0, min(v.top, total-page))
	m.viewer = &v
	return m, nil
}

func (m model) viewerView() string {
	t := m.theme
	v := m.viewer
	rows := m.viewerRows()
	text := m.viewerLines()
	top := max(0, min(v.top, len(text)-rows)) // the window may have grown since
	lines := []string{m.line(t.Bar, seg{" " + v.title + " ", t.BarAccent.Bold(true)})}
	for i := top; i < top+rows; i++ {
		if i < len(text) {
			lines = append(lines, m.line(t.Body, highlight(" "+text[i], t.Label)...))
		} else {
			lines = append(lines, m.line(t.Body))
		}
	}
	keys := []seg{{" ", lipgloss.NewStyle()}, {"↑↓", t.BarAccent}, {" scroll  ", t.BarDim},
		{"esc", t.BarAccent}, {" close", t.BarDim}}
	if len(text) > rows {
		end := min(len(text), top+rows)
		keys = append(keys, seg{"  " + strconv.Itoa(top+1) + "–" + strconv.Itoa(end) + " of " + strconv.Itoa(len(text)), t.BarDim})
	}
	lines = append(lines, m.line(t.Bar, keys...))
	return strings.Join(lines, "\n")
}

// highlight splits s at {braces}: the text inside is drawn in hl, the
// braces themselves are dropped.
func highlight(s string, hl lipgloss.Style) []seg {
	var out []seg
	plain := lipgloss.NewStyle()
	for s != "" {
		i := strings.IndexByte(s, '{')
		j := strings.IndexByte(s[max(i, 0):], '}')
		if i < 0 || j < 0 {
			out = append(out, seg{s, plain})
			break
		}
		j += i
		out = append(out, seg{s[:i], plain}, seg{s[i+1 : j], hl})
		s = s[j+1:]
	}
	return out
}

// helpLines is the help screen: what the program is, the version and build,
// and every key.
func helpLines() []string {
	lines := version.Report(true)
	lines = append(lines, "",
		"{Keys}",
		"  {↑ ↓} or {j k}        move              {pgup pgdn}   a page at a time",
		"  {home end} or {g G}   first / last      {~}           your home folder",
		"  {→} or {l}            into a folder     {← h u}       up a level",
		"  {enter}             open the file in the browser (serving its folder first",
		"                    if it isn't served), or go into the folder",
		"  {o}                 open what's under the cursor in the browser",
		"  {s}                 serve the folder you're in     {x}  stop serving",
		"  {b}                 open the served site's home page",
		"  {/}                 filter by name ({enter} keeps it, {esc} clears it)",
		"  {y}                 copy the URL     {Y}  copy its network address",
		"  {Q}                 show the network address as a QR code, for your phone",
		"  {L}                 request log ({f} failures only, {L} or {esc} back)",
		"  {a}                 show and serve hidden files",
		"  {r}                 refresh           {c}  switch colours",
		"  {w}                 what's new        {?}  this help",
		"  {m}                 a menu of every action, for when the footer can't fit them",
		"  {q}                 quit",
		"",
		"Serving your home folder, a folder above it or the top of a disk, or",
		"replacing the folder being served with {enter} or {o}, takes the key",
		"pressed twice.",
		"",
		"Run {ks --help} for the command-line options. Press {esc} to close.",
	)
	return lines
}
