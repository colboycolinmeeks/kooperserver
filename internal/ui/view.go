// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/mattn/go-runewidth"

	"github.com/colboycolinmeeks/kooperserver/internal/server"
	"github.com/colboycolinmeeks/kooperserver/internal/textutil"
	"github.com/colboycolinmeeks/kooperserver/internal/version"
)

// listRows is how many rows the list has: the window less the title,
// location, column headers, rule, two info lines, status line and footer.
func (m model) listRows() int { return max(1, m.height-8) }

func (m *model) clamp() {
	rows := m.listRows()
	m.cur = max(0, min(m.cur, len(m.files)-1))
	if m.cur < m.off {
		m.off = m.cur
	}
	if m.cur >= m.off+rows {
		m.off = m.cur - rows + 1
	}
	m.off = max(0, min(m.off, len(m.files)-rows))
}

// Widths of the list's columns.
const (
	colSize = 9
	colTime = 16 // 2006-01-02 15:04
	gap     = 2
	minName = 12
)

func (m model) columns() (size, when bool) {
	w := m.width - 2 - minName
	return w >= gap+colSize, w >= 2*gap+colSize+colTime
}

func (m model) nameWidth() int {
	w := m.width - 2
	size, when := m.columns()
	if size {
		w -= gap + colSize
	}
	if when {
		w -= gap + colTime
	}
	return max(1, w)
}

// seg is a piece of a line drawn in one style.
type seg struct {
	text  string
	style lipgloss.Style
}

// render draws segs on base, cut or padded to exactly width cells, so the
// base background fills the whole space.
func render(base lipgloss.Style, width int, segs ...seg) string {
	var b strings.Builder
	used := 0
	for _, sg := range segs {
		t := textutil.Clean(sg.text) // every piece of text on screen passes through here
		if t == "" || used >= width {
			continue
		}
		if used+runewidth.StringWidth(t) > width {
			t = runewidth.Truncate(t, width-used, "…")
		}
		b.WriteString(sg.style.Inherit(base).Render(t))
		used += runewidth.StringWidth(t)
	}
	if used < width {
		b.WriteString(base.Render(strings.Repeat(" ", width-used)))
	}
	return b.String()
}

func (m model) line(base lipgloss.Style, segs ...seg) string {
	return render(base, m.width, segs...)
}

func (m model) View() string {
	if m.qr != nil {
		return m.qrViewString()
	}
	if m.viewer != nil {
		return m.viewerView()
	}
	t := m.theme
	plain := lipgloss.NewStyle()

	lines := []string{m.titleLine(), m.locationLine(), m.headerLine()}
	var reqs []server.RequestLog
	if m.showLog {
		reqs = m.logRows()
	}
	for i := 0; i < m.listRows(); i++ {
		if m.showLog {
			lines = append(lines, m.logRow(reqs, m.logOff+i))
		} else {
			lines = append(lines, m.row(m.off+i))
		}
	}
	lines = append(lines, m.line(t.Body, seg{strings.Repeat(t.RuleChar, max(0, m.width)), t.Rule}))

	info := m.info()
	lines = append(lines, m.line(t.Body, info[0]...), m.line(t.Body, info[1]...))

	switch {
	case m.filtering:
		lines = append(lines, m.line(t.Body, seg{" /", t.Label}, seg{m.filter + "▏", t.Message},
			seg{fmt.Sprintf("  %d of %d · enter keeps it · esc clears", len(m.files), len(m.all)), t.Dim}))
	case m.flash != "" && m.flashErr:
		lines = append(lines, m.line(t.Body, seg{" ", plain}, seg{" " + m.flash + " ", t.Error}))
	case m.failure != nil:
		l := m.failure
		segs := []seg{{" Failed: ", t.Warn},
			{l.When.Format("15:04:05") + " " + l.Method + " " + l.Path + " ", plain},
			{fmt.Sprint(l.Status), t.Warn}}
		if more := m.unseen - 1; more > 0 {
			segs = append(segs, seg{fmt.Sprintf("  · and %d more since your last key", more), t.Dim})
		}
		lines = append(lines, m.line(t.Body, segs...))
	case m.flash != "":
		lines = append(lines, m.line(t.Body, seg{" " + m.flash, t.Message}))
	case m.lastReq != nil:
		l := m.lastReq
		st := plain
		if l.Status >= 400 {
			st = t.Warn
		}
		lines = append(lines, m.line(t.Body, seg{" Last request: ", t.Label},
			seg{l.When.Format("15:04:05") + " " + l.Method + " " + l.Path + " ", plain},
			seg{fmt.Sprint(l.Status), st}))
	case m.srv.Root() == "":
		lines = append(lines, m.line(t.Body,
			seg{" Nothing is being served yet. Find your folder and press s to serve it.", t.Dim}))
	default:
		lines = append(lines, m.line(t.Body, seg{" Waiting for requests…", t.Dim}))
	}
	lines = append(lines, m.footer())
	if m.menu != nil {
		lines = m.drawMenu(lines)
	}
	return strings.Join(lines, "\n")
}

// PagesText says how many pages are listening for live reload.
func PagesText(n int) string {
	switch n {
	case 0:
		return "no pages open"
	case 1:
		return "1 page"
	}
	return fmt.Sprintf("%d pages", n)
}

func (m model) titleLine() string {
	t := m.theme
	bold := lipgloss.NewStyle().Bold(true)
	root := m.srv.Root()
	if root == "" {
		return m.line(t.Bar, seg{" ks " + version.Version + " ", t.BarAccent}, seg{" " + m.base + "/", bold},
			seg{"   not serving anything · s serves the folder you're in", t.BarDim})
	}
	// Most important first, as a narrow window cuts the end off: failures,
	// then whether live reload is listening, then the rest.
	live := " · live reload off"
	if m.srv.Reload != nil {
		live = " · live: " + PagesText(m.srv.Reload.Pages())
	}
	more := " · no index page"
	if idx := server.FindIndex(os.DirFS(root), "."); idx != "" {
		more = " · default page " + idx
	}
	if n := m.srv.Requests(); n == 1 {
		more += " · 1 request"
	} else {
		more += fmt.Sprintf(" · %d requests", n)
	}
	segs := []seg{{" ks " + version.Version + " ", t.BarAccent}, {" " + m.base + "/", bold},
		{"   serving ", t.BarDim}, {m.prettyPath(root), bold}}
	if server.BroadFolder(root, m.home) {
		segs = append(segs, seg{" ", t.BarDim}, seg{" ⚠ everything below it ", t.Error})
	}
	if m.failed > 0 {
		segs = append(segs, seg{" ", t.BarDim}, seg{fmt.Sprintf(" %d failed ", m.failed), t.Error})
	}
	segs = append(segs, seg{live, t.BarDim}, seg{more, t.BarDim})
	if m.listenNote != "" {
		segs = append(segs, seg{" · " + m.listenNote, t.BarDim})
	}
	return m.line(t.Bar, segs...)
}

// locationLine shows the folder being browsed, and how it relates to the
// folder being served.
func (m model) locationLine() string {
	t := m.theme
	if m.showLog {
		what := fmt.Sprintf(" Requests: the last %d, newest first", len(m.reqLog))
		if m.logBad {
			what = fmt.Sprintf(" Failed requests: %d of the last %d, newest first", len(m.logRows()), len(m.reqLog))
		}
		return m.line(t.Body, seg{what, t.Label})
	}
	root := m.srv.Root()
	var mark string
	switch {
	case root == "":
	case m.dir == root:
		mark = " ● served"
	case m.srv.BehindLink(root, m.dir):
		mark = " ● not served: reached through a link out of the served folder"
	case server.Within(root, m.dir):
		mark = " ● inside the served folder"
	}
	path := m.prettyPath(m.dir)
	if !strings.HasSuffix(path, string(filepath.Separator)) {
		path += string(filepath.Separator)
	}
	note := ""
	if m.filter != "" {
		note = fmt.Sprintf("  · filter %q: %d of %d", m.filter, len(m.files), len(m.all))
	}
	if m.reading != "" {
		note += "  · reading " + filepath.Base(m.reading) + "…"
	}
	// Keep the end of a long path, which names the folder.
	path = textutil.TruncLeft(path, m.width-1-runewidth.StringWidth(mark+note))
	return m.line(t.Body, seg{" " + path, t.Label}, seg{mark, t.Index}, seg{note, t.Dim})
}

func (m model) headerLine() string {
	h := m.theme.Header
	plain := lipgloss.NewStyle()
	if m.showLog {
		return m.line(m.theme.Body, seg{"  " + logCells("TIME", "METHOD", "STATUS", "TOOK", "PATH", m.width-2), h})
	}
	segs := []seg{{"  ", plain}, {textutil.Pad("NAME", m.nameWidth()), h}}
	size, when := m.columns()
	if size {
		segs = append(segs, seg{strings.Repeat(" ", gap), plain}, seg{textutil.PadLeft("SIZE", colSize), h})
	}
	if when {
		segs = append(segs, seg{strings.Repeat(" ", gap), plain}, seg{"MODIFIED", h})
	}
	return m.line(m.theme.Body, segs...)
}

func (m model) row(i int) string {
	t := m.theme
	plain := lipgloss.NewStyle()
	if i == 0 && m.filesErr != nil {
		return m.line(t.Body, seg{"  ", plain}, seg{m.filesErr.Error(), t.Error})
	}
	if i == 0 && len(m.files) == 0 && len(m.all) > 0 {
		return m.line(t.Body, seg{fmt.Sprintf("  Nothing here matches %q · esc clears the filter", m.filter), t.Dim})
	}
	if i == 0 && len(m.files) == 0 {
		return m.line(t.Body, seg{"  (empty folder)", t.Dim})
	}
	if i >= len(m.files) {
		return m.line(t.Body)
	}
	e := m.files[i]
	cur := i == m.cur
	base := t.Body
	if cur {
		base = t.Selected
	}

	name, nameStyle, mark := e.Name, plain, ""
	size, sizeStyle, markStyle := server.HumanSize(e.Size), t.Dim, t.Index
	switch {
	case e.IsDir:
		name += "/"
		size = ""
		nameStyle = t.Folder
		if filepath.Join(m.dir, e.Name) == m.srv.Root() {
			mark = " ● served"
		}
	case e.Broken:
		name += " (broken link)"
		nameStyle = t.Dim
		markStyle = t.Dim
	case slices.Contains(server.IndexFiles, e.Name):
		nameStyle = t.Index
	case server.IsHidden(e.Name):
		nameStyle = t.Dim
	}
	if e.Link {
		if target, err := os.Readlink(filepath.Join(m.dir, e.Name)); err == nil {
			if mark == "" {
				markStyle = t.Dim
			}
			// Keep the end of a long target, which names it.
			room := m.nameWidth()/2 - runewidth.StringWidth(mark+" → ")
			mark += " → " + textutil.TruncLeft(target, max(8, room))
		}
	}
	prefix := "  "
	if cur {
		// One solid bar, nothing breaking it up.
		prefix = "▶ "
		nameStyle, sizeStyle, markStyle = plain, plain, plain
	}
	nw := m.nameWidth()
	mark = textutil.Pad(mark, min(runewidth.StringWidth(mark), nw/2))
	name = strings.TrimRight(textutil.Pad(name, nw-runewidth.StringWidth(mark)), " ")
	fill := strings.Repeat(" ", max(0, nw-runewidth.StringWidth(name+mark)))
	segs := []seg{{prefix, plain}, {name, nameStyle}, {mark, markStyle}, {fill, plain}}
	showSize, showWhen := m.columns()
	if showSize {
		segs = append(segs, seg{strings.Repeat(" ", gap), plain}, seg{textutil.PadLeft(size, colSize), sizeStyle})
	}
	if showWhen {
		segs = append(segs, seg{strings.Repeat(" ", gap), plain},
			seg{e.ModTime.Format("2006-01-02 15:04"), sizeStyle})
	}
	return m.line(base, segs...)
}

// logCells lays out a request-log row to width cells: the path takes
// what the fixed columns leave.
func logCells(when, method, status, took, path string, width int) string {
	fixed := 8 + gap + 7 + gap + 6 + gap + 9 + gap
	return textutil.Pad(when, 8) + "  " + textutil.Pad(method, 7) + "  " + textutil.Pad(status, 6) + "  " +
		textutil.Pad(path, max(1, width-fixed)) + "  " + textutil.PadLeft(took, 9)
}

func (m model) logRow(reqs []server.RequestLog, i int) string {
	t := m.theme
	if i == 0 && len(reqs) == 0 {
		msg := "  No requests yet."
		if m.logBad {
			msg = "  No failed requests. f shows every request."
		}
		return m.line(t.Body, seg{msg, t.Dim})
	}
	if i >= len(reqs) {
		return m.line(t.Body)
	}
	l := reqs[i]
	style := lipgloss.NewStyle()
	if failedRequest(l) {
		style = t.Warn
	}
	took := l.Took.Round(100 * time.Microsecond).String()
	return m.line(t.Body, seg{"  " + logCells(l.When.Format("15:04:05"), l.Method, fmt.Sprint(l.Status), took, l.Path, m.width-2), style})
}

// info describes what is under the cursor: its URL if it is being served,
// and what the keys will do with it.
func (m model) info() [2][]seg {
	t := m.theme
	plain := lipgloss.NewStyle()
	if m.showLog {
		f := "f shows only failed requests"
		if m.logBad {
			f = "f shows every request"
		}
		return [2][]seg{
			{{" Request log", t.Label}, {fmt.Sprintf("  %d failed since this folder was served", m.failed), t.Dim}},
			{{"      ↑↓ scroll · " + f + " · L or esc goes back to the files", t.Dim}},
		}
	}
	here := filepath.Base(m.dir) + string(filepath.Separator)
	p, isDir := m.dir, true
	e, ok := m.selFile()
	if ok {
		p, isDir = filepath.Join(m.dir, e.Name), e.IsDir
	}

	if m.srv.BehindLink(m.srv.Root(), p) {
		return [2][]seg{
			{{" Path ", t.Label}, {m.prettyPath(p), plain},
				{"  not served: behind a link out of the served folder", t.Dim}},
			{{"      " + linkHint, t.Dim}},
		}
	}

	// Serving something new replaces what is served now: say so.
	instead := ""
	if root := m.srv.Root(); root != "" {
		instead = " instead of " + m.prettyPath(root)
	}
	var hint string
	u := m.urlFor(p, isDir)
	switch {
	case !ok && u != "":
		hint = "o opens this folder in the browser"
	case !ok:
		hint = "s serves this folder" + instead
	case !isDir && u != "":
		hint = "enter opens it in the browser"
	case !isDir && instead != "":
		hint = "enter serves " + here + instead + " and opens this file (press it twice)"
	case !isDir:
		hint = "enter serves " + here + " and opens this file · s serves " + here
	case u != "":
		hint = "enter goes into it · o opens it in the browser"
	case instead != "":
		hint = "enter goes into it · o serves it" + instead + " and opens it (press it twice)"
	default:
		hint = "enter goes into it · o serves it and opens it"
	}
	if isDir {
		if idx := server.FindIndex(os.DirFS(p), "."); idx != "" {
			hint = "Has " + idx + " · " + hint
		} else {
			hint = "No index page (the browser would list its files) · " + hint
		}
	}

	line1 := []seg{{" URL  ", t.Label}, {u, plain}}
	if u == "" {
		line1 = []seg{{" Path ", t.Label}, {m.prettyPath(p), plain}, {"  not served", t.Dim}}
	}
	return [2][]seg{line1, {{"      " + hint, t.Dim}}}
}

func (m model) footer() string {
	t := m.theme
	// The most used keys, most important first, as many as fit whole;
	// m (the menu of every action) and q always come last, so that
	// whatever doesn't fit can still be found.
	keys := []menuItem{
		{"enter", "open"},
		{"s", "serve"},
		{"o", "browser"},
		{"/", "filter"},
		{"L", "requests"},
		{"y", "copy URL"},
		{"b", "site"},
		{"x", "stop"},
		{"↑↓", "move"},
		{"←→", "up/into"},
		{"?", "help"},
	}
	pinned := []menuItem{{"m", "menu"}, {"q", "quit"}}
	switch {
	case m.filtering:
		keys, pinned = []menuItem{{"type", "to filter"}, {"enter", "keep it"}, {"esc", "clear"}, {"↑↓", "move"}}, nil
	case m.showLog:
		keys, pinned = []menuItem{{"↑↓", "scroll"}, {"f", "failures only"}, {"L esc", "back to files"}, {"q", "quit"}}, nil
	}
	width := func(items []menuItem) int {
		w := 1 // the leading space
		for i, k := range items {
			if i > 0 {
				w += 2
			}
			w += runewidth.StringWidth(k.key) + 1 + runewidth.StringWidth(k.desc)
		}
		return w
	}
	var shown []menuItem
	for i, k := range keys {
		if width(append(slices.Clone(keys[:i]), append([]menuItem{k}, pinned...)...)) > m.width {
			break
		}
		shown = append(shown, k)
	}
	keys = append(shown, pinned...)
	segs := []seg{{" ", lipgloss.NewStyle()}}
	for i, k := range keys {
		if i > 0 {
			segs = append(segs, seg{"  ", t.BarDim})
		}
		segs = append(segs, seg{k.key, t.BarAccent}, seg{" " + k.desc, t.BarDim})
	}
	return m.line(t.Bar, segs...)
}
