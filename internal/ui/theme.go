// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Theme holds every style used on screen. Styles applied to a piece of a
// line only need a foreground: the background comes from the line's base
// style (Body, Bar or Selected).
type Theme struct {
	Name string

	Body      lipgloss.Style // list lines
	Bar       lipgloss.Style // title bar and footer bar
	BarAccent lipgloss.Style // program name in the title, hot keys in the footer
	BarDim    lipgloss.Style // secondary text in the bars
	Header    lipgloss.Style // column headings
	Label     lipgloss.Style // "URL" and other labels below the panes
	Selected  lipgloss.Style // current row
	Folder    lipgloss.Style // folder names
	Index     lipgloss.Style // index.html / index.htm
	Dim       lipgloss.Style // sizes, dates, hints, hidden files
	Rule      lipgloss.Style // line above the info lines
	RuleChar  string         // the rule character
	Message   lipgloss.Style // flash messages
	Warn      lipgloss.Style // requests that failed (4xx, 5xx)
	Error     lipgloss.Style // errors
}

const DefaultTheme = "blue"

var themes = map[string]func() Theme{
	"blue": blueTheme,
	"bw":   bwTheme,
}

func ThemeNames() []string {
	var names []string
	for n := range themes {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func LookupTheme(name string) (Theme, error) {
	if name == "" {
		name = DefaultTheme
	}
	f, ok := themes[strings.ToLower(name)]
	if !ok {
		return Theme{}, fmt.Errorf("unknown theme %q (have: %s)", name, strings.Join(ThemeNames(), ", "))
	}
	return f(), nil
}

// nextTheme returns the theme after t, in name order.
func nextTheme(t Theme) Theme {
	names := ThemeNames()
	for i, n := range names {
		if n == t.Name {
			return themes[names[(i+1)%len(names)]]()
		}
	}
	return themes[DefaultTheme]()
}

// blueTheme is the classic DOS editor look shared by the Kooper tools: white
// on blue, black-on-cyan bars, white-on-green selection, yellow titles.
// Colours come from the fixed part of the 256-colour palette (16-255),
// which terminal colour schemes don't remap.
func blueTheme() Theme {
	c := func(n int) lipgloss.Color { return lipgloss.Color(fmt.Sprint(n)) }
	var (
		black     = c(16)
		white     = c(231)
		blue      = c(21)
		green     = c(28)
		cyan      = c(30)
		lightcyan = c(123)
		maroon    = c(88)
		yellow    = c(227)
		silver    = c(250)
		orange    = c(215)
	)
	fg := func(col lipgloss.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(col) }
	return Theme{
		Name:      "blue",
		Body:      lipgloss.NewStyle().Foreground(white).Background(blue),
		Bar:       lipgloss.NewStyle().Foreground(black).Background(cyan),
		BarAccent: fg(black).Bold(true),
		BarDim:    fg(black),
		Header:    fg(yellow).Bold(true),
		Label:     fg(yellow).Bold(true),
		Selected:  lipgloss.NewStyle().Foreground(white).Background(green).Bold(true),
		Folder:    fg(yellow),
		Index:     fg(lightcyan).Bold(true),
		Dim:       fg(silver),
		Rule:      fg(white),
		RuleChar:  "═",
		Message:   fg(white).Bold(true),
		Warn:      fg(orange).Bold(true),
		Error:     lipgloss.NewStyle().Foreground(white).Background(maroon).Bold(true),
	}
}

// bwTheme sets no colours at all: everything is drawn in the terminal's own
// text colour on its own background, told apart with bold, underline and
// reverse video. The 16 basic colours can't be used: colour schemes remap
// them freely, and in many "bright black" (gray) is the background colour
// and yellow or cyan vanish on a light background, which hid text. Without
// colours the text is readable on every scheme, light or dark.
func bwTheme() Theme {
	plain := lipgloss.NewStyle()
	bold := plain.Bold(true)
	bar := plain.Reverse(true)
	return Theme{
		Name:      "bw",
		Body:      plain,
		Bar:       bar,
		BarAccent: bold,
		BarDim:    plain,
		Header:    bold.Underline(true),
		Label:     bold,
		Selected:  bar.Bold(true),
		Folder:    bold,
		Index:     bold.Underline(true),
		Dim:       plain,
		Rule:      plain,
		RuleChar:  "─",
		Message:   bold,
		Warn:      bold.Underline(true),
		Error:     bar.Bold(true),
	}
}
