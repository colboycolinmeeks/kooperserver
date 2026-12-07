// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/colboycolinmeeks/kooperserver/internal/server"
	"github.com/colboycolinmeeks/kooperserver/internal/version"
)

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.clamp()
	case RequestMsg:
		l := server.RequestLog(msg)
		m.lastReq = &l
		const keep = 500
		if len(m.reqLog) >= keep {
			m.reqLog = append(m.reqLog[:0], m.reqLog[len(m.reqLog)-keep+1:]...)
		}
		m.reqLog = append(m.reqLog, l)
		if m.showLog && m.logOff > 0 {
			m.logOff++ // keep the same requests in view as new ones arrive on top
		}
		if failedRequest(l) {
			m.failed++
			m.unseen++
			m.failure = &l
		}
	case dirMsg:
		m.gotDir(msg)
	case PagesMsg:
		// Nothing to keep: the title reads the number when it is drawn.
	case ChangeMsg:
		m.noteChange(msg)
	case tea.KeyMsg:
		// A key dismisses the failure on screen; one hidden behind an
		// error message stays until it has been seen.
		if !(m.flash != "" && m.flashErr) {
			m.failure, m.unseen = nil, 0
		}
		m.flash = ""
		return m.handleKey(msg)
	}
	return m, nil
}

func (m model) handleKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch {
	case m.qr != nil:
		return m.handleQRKey(msg)
	case m.menu != nil:
		return m.handleMenuKey(msg)
	case m.viewer != nil:
		return m.handleViewerKey(msg)
	case m.filtering:
		return m.filterKey(msg)
	case m.showLog:
		return m.logKey(msg)
	}
	e, ok := m.selFile()
	p := filepath.Join(m.dir, e.Name)
	// A confirmation lasts for the next key only.
	m.key, m.armed, m.confirm = msg.String(), m.confirm, nil
	var cmd tea.Cmd // a folder read, if the key starts one
	switch m.key {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "up", "k":
		m.cur--
	case "down", "j":
		m.cur++
	case "pgup", "ctrl+u":
		m.cur -= m.listRows()
	case "pgdown", "ctrl+d":
		m.cur += m.listRows()
	case "home", "g":
		m.cur = 0
	case "end", "G":
		m.cur = len(m.files) - 1
	case "enter":
		switch {
		case !ok:
		case e.IsDir:
			cmd = m.chdir(p, "")
		default:
			m.openItem(p, false)
		}
	case "right", "l":
		if ok && e.IsDir {
			cmd = m.chdir(p, "")
		}
	case "left", "h", "backspace", "u":
		cmd = m.goUp()
	case "~":
		if m.home != "" {
			cmd = m.chdir(m.home, "")
		}
	case "o":
		if ok {
			m.openItem(p, e.IsDir)
		} else {
			m.openItem(m.dir, true)
		}
	case "s":
		m.serveFolder(m.dir)
	case "x":
		if m.srv.Root() == "" {
			m.setFlash("Nothing is being served", false)
			break
		}
		m.srv.SetRoot("")
		m.failed = 0
		m.setFlash("Stopped serving · s serves the folder you're in", false)
	case "b":
		if m.srv.Root() == "" {
			m.setFlash("Nothing is being served yet · s serves the folder you're in", false)
			break
		}
		m.openURL(m.base+"/", "")
	case "a":
		m.showHidden = !m.showHidden
		m.srv.SetShowHidden(m.showHidden)
		cmd = m.reload(e.Name)
		if m.showHidden {
			m.setFlash("Showing and serving hidden files", false)
		} else {
			m.setFlash("Hidden files are not shown or served", false)
		}
	case "r":
		cmd = m.reload(e.Name)
		m.setFlash("Refreshed", false)
	case "c":
		m.theme = nextTheme(m.theme)
		m.setFlash("Colours: "+m.theme.Name+" (start with -theme "+m.theme.Name+" or set KS_THEME to keep it)", false)
	case "/":
		m.filtering = true
	case "esc":
		if m.filter != "" {
			m.filter = ""
			m.applyFilter(e.Name)
		}
	case "?":
		m.viewer = &textView{title: "Help · " + version.AppName + " " + version.Version, lines: helpLines()}
	case "w":
		m.viewer = &textView{title: "What's new in " + version.AppName + " " + version.Version, lines: version.WhatsNew()}
	case "L":
		m.showLog, m.logOff = true, 0
		m.failure, m.unseen = nil, 0 // the log shows them all
	case "y", "Y":
		m.copyURL(p, e.IsDir, ok, m.key == "Y")
	case "Q":
		m.showQR(p, e.IsDir, ok)
	case "m":
		m.menu = &menuState{}
	}
	m.clamp()
	return m, cmd
}

// noteChange says which files live reload has just told the pages about,
// unless an error is waiting to be seen.
func (m *model) noteChange(paths []string) {
	if m.flash != "" && m.flashErr {
		return
	}
	var names []string
	for _, p := range paths {
		if n := strings.TrimPrefix(p, "/"); n != "" {
			p = n
		}
		names = append(names, p)
	}
	list := strings.Join(names, ", ")
	if len(names) > 3 {
		list = strings.Join(names[:3], ", ") + fmt.Sprintf(" and %d more", len(names)-3)
	}
	m.setFlash("Changed "+list+" · reloading the pages that use it", false)
}

// filterKey handles a key while the filter is being typed: the list
// narrows as you type.
func (m model) filterKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	e, _ := m.selFile()
	switch msg.Type {
	case tea.KeyCtrlC:
		return m, tea.Quit
	case tea.KeyEsc:
		m.filter, m.filtering = "", false
	case tea.KeyEnter:
		m.filtering = false // keep the filter, back to the usual keys
	case tea.KeyBackspace:
		if m.filter == "" {
			m.filtering = false
		} else {
			r := []rune(m.filter)
			m.filter = string(r[:len(r)-1])
		}
	case tea.KeyUp:
		m.cur--
	case tea.KeyDown:
		m.cur++
	case tea.KeyPgUp:
		m.cur -= m.listRows()
	case tea.KeyPgDown:
		m.cur += m.listRows()
	case tea.KeySpace:
		m.filter += " "
	case tea.KeyRunes:
		m.filter += string(msg.Runes)
	default:
		return m, nil
	}
	if msg.Type != tea.KeyUp && msg.Type != tea.KeyDown && msg.Type != tea.KeyPgUp && msg.Type != tea.KeyPgDown {
		m.applyFilter(e.Name)
	}
	m.clamp()
	return m, nil
}

// logKey handles a key while the request log is on screen.
func (m model) logKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit
	case "L", "esc", "left", "h", "backspace":
		m.showLog = false
	case "f":
		m.logBad, m.logOff = !m.logBad, 0
	case "up", "k":
		m.logOff--
	case "down", "j":
		m.logOff++
	case "pgup", "ctrl+u":
		m.logOff -= m.listRows()
	case "pgdown", "ctrl+d":
		m.logOff += m.listRows()
	case "home", "g":
		m.logOff = 0
	case "end", "G":
		m.logOff = len(m.logRows())
	default:
		m.setFlash("L or esc goes back to the files · f shows only failures", false)
	}
	m.logOff = max(0, min(m.logOff, len(m.logRows())-m.listRows()))
	return m, nil
}

// logRows are the requests the log shows, newest first.
func (m model) logRows() []server.RequestLog {
	var out []server.RequestLog
	for i := len(m.reqLog) - 1; i >= 0; i-- {
		if !m.logBad || failedRequest(m.reqLog[i]) {
			out = append(out, m.reqLog[i])
		}
	}
	return out
}

// copyURL puts the URL of p on the clipboard, or with network set, its
// address on the local network.
func (m *model) copyURL(p string, isDir, ok, network bool) {
	if !ok {
		p, isDir = m.dir, true
	}
	u := m.urlFor(p, isDir)
	switch {
	case u == "":
		m.setFlash("Not served, so it has no URL to copy · s serves this folder", false)
		return
	case network && m.networkBase() == "":
		m.setFlash("ks isn't listening on the network · start it with --host 0.0.0.0", false)
		return
	case network:
		u = m.networkBase() + strings.TrimPrefix(u, m.base)
	}
	if err := m.copy(u); err != nil {
		m.setFlash("Could not copy: "+err.Error(), true)
		return
	}
	m.setFlash("Copied "+u, false)
}
