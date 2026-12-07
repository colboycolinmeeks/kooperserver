// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	"net"
	"net/url"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"rsc.io/qr"
)

// qrView shows a URL as a QR code over everything (Q), so a phone on the
// same network can open the site by pointing its camera at the screen.
type qrView struct {
	url  string
	code *qr.Code
}

// networkBase is the site's address on the local network, without a
// trailing slash, or "" if ks can't be reached from there: listening on
// every interface (--host 0.0.0.0), or on an address that isn't this
// machine's own loopback.
func (m model) networkBase() string {
	if m.netBase != "" {
		return m.netBase
	}
	if u, err := url.Parse(m.base); err == nil {
		if ip := net.ParseIP(u.Hostname()); ip != nil && !ip.IsLoopback() && !ip.IsUnspecified() {
			return m.base
		}
	}
	return ""
}

// showQR shows the network address of p (or of the folder, without ok)
// as a QR code.
func (m *model) showQR(p string, isDir, ok bool) {
	if !ok {
		p, isDir = m.dir, true
	}
	u := m.urlFor(p, isDir)
	nb := m.networkBase()
	switch {
	case u == "":
		m.setFlash("Not served, so it has no URL to show · s serves this folder", false)
		return
	case nb == "":
		m.setFlash("The QR code is for opening the site on your phone, so ks must be on the network · start it with --host 0.0.0.0", false)
		return
	}
	u = nb + strings.TrimPrefix(u, m.base)
	code, err := qr.Encode(u, qr.L)
	if err != nil {
		m.setFlash("Could not make a QR code: "+err.Error(), true)
		return
	}
	m.viewer = nil
	m.qr = &qrView{url: u, code: code}
}

// handleQRKey closes the QR code on any key.
func (m model) handleQRKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.String() == "ctrl+c" {
		return m, tea.Quit
	}
	m.qr = nil
	return m, nil
}

// qrRows draws the code, with a quiet (light) margin of quiet modules all
// round, two modules to a character cell: ▀ is a light module over a dark
// one, ▄ the reverse, █ two light ones. Drawn light-on-dark, so it scans
// the right way round in the explicit colours, and still on a dark
// terminal that shows no colours.
func qrRows(code *qr.Code, quiet int) []string {
	size := code.Size + 2*quiet
	light := func(x, y int) bool {
		if y >= size {
			return false // below the code, when its height is odd
		}
		x, y = x-quiet, y-quiet
		return x < 0 || y < 0 || x >= code.Size || y >= code.Size || !code.Black(x, y)
	}
	var rows []string
	for y := 0; y < size; y += 2 {
		var b strings.Builder
		for x := 0; x < size; x++ {
			switch top, bottom := light(x, y), light(x, y+1); {
			case top && bottom:
				b.WriteString("█")
			case top:
				b.WriteString("▀")
			case bottom:
				b.WriteString("▄")
			default:
				b.WriteString(" ")
			}
		}
		rows = append(rows, b.String())
	}
	return rows
}

func (m model) qrViewString() string {
	t := m.theme
	q := m.qr
	rows := m.viewerRows()
	// The standard margin is 4 modules; 2 still scans, if 4 doesn't fit.
	var code []string
	for _, quiet := range []int{4, 2} {
		code = qrRows(q.code, quiet)
		if len(code) <= rows && len([]rune(code[0])) <= m.width {
			break
		}
		code = nil
	}

	lines := []string{m.line(t.Bar, seg{" Scan to open on your phone ", t.BarAccent.Bold(true)}, seg{" " + q.url, t.BarDim})}
	if code == nil {
		need := qrRows(q.code, 2)
		lines = append(lines, m.line(t.Body, seg{fmt.Sprintf(" Make the window at least %d×%d to show the QR code.",
			len([]rune(need[0])), len(need)+2), t.Error}))
	}
	style := lipgloss.NewStyle().Foreground(lipgloss.Color("231")).Background(lipgloss.Color("16"))
	for _, row := range code {
		pad := strings.Repeat(" ", max(0, (m.width-len([]rune(row)))/2))
		lines = append(lines, m.line(t.Body, seg{pad, lipgloss.NewStyle()}, seg{row, style}))
	}
	for len(lines) < rows+1 {
		lines = append(lines, m.line(t.Body))
	}
	lines = append(lines, m.line(t.Bar, seg{" ", lipgloss.NewStyle()}, seg{"any key", t.BarAccent}, seg{" closes", t.BarDim}))
	return strings.Join(lines, "\n")
}
