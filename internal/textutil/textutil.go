// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package textutil makes text safe to write to a terminal and fits it to
// columns.
package textutil

import (
	"strings"
	"unicode/utf8"

	"github.com/mattn/go-runewidth"
)

// Clean makes s safe to write to a terminal by replacing control
// characters (C0, DEL, C1) and invalid UTF-8 with '?'. File names can hold
// escape sequences that would otherwise rewrite the screen.
func Clean(s string) string {
	unsafe := func(r rune, size int) bool {
		return r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) ||
			(r == utf8.RuneError && size == 1)
	}
	i := 0
	for i < len(s) {
		r, size := utf8.DecodeRuneInString(s[i:])
		if unsafe(r, size) {
			break
		}
		i += size
	}
	if i == len(s) {
		return s // the usual case: nothing to replace
	}
	var b strings.Builder
	b.Grow(len(s))
	b.WriteString(s[:i])
	for i < len(s) {
		r, size := utf8.DecodeRuneInString(s[i:])
		if unsafe(r, size) {
			b.WriteByte('?')
		} else {
			b.WriteString(s[i : i+size])
		}
		i += size
	}
	return b.String()
}

// Pad cleans s, then truncates or right-pads it to exactly w display cells.
func Pad(s string, w int) string {
	s = Clean(s)
	if runewidth.StringWidth(s) > w {
		s = runewidth.Truncate(s, w, "…")
	}
	return runewidth.FillRight(s, w)
}

// PadLeft is Pad, aligned right.
func PadLeft(s string, w int) string {
	s = Clean(s)
	if runewidth.StringWidth(s) > w {
		s = runewidth.Truncate(s, w, "…")
	}
	return runewidth.FillLeft(s, w)
}

// TruncLeft cleans s and, if it is wider than w cells, cuts it from the
// left, marking the cut with "…".
func TruncLeft(s string, w int) string {
	s = Clean(s)
	if runewidth.StringWidth(s) <= w || w < 2 {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && runewidth.StringWidth(string(r))+1 > w {
		r = r[1:]
	}
	return "…" + string(r)
}
