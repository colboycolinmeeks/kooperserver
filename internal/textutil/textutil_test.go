// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package textutil

import "testing"

func TestClean(t *testing.T) {
	cases := map[string]string{
		"plain.html":       "plain.html",
		"naïve 日本.txt":     "naïve 日本.txt",
		"a\x1b[2Jb":        "a?[2Jb",
		"tab\there\nnl":    "tab?here?nl",
		"del\x7f c1\u009b": "del? c1?",
		"bad \xff utf8":    "bad ? utf8",
		"":                 "",
	}
	for in, want := range cases {
		if got := Clean(in); got != want {
			t.Errorf("Clean(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPad(t *testing.T) {
	cases := []struct {
		s     string
		w     int
		left  string
		right string
	}{
		{"abc", 5, "abc  ", "  abc"},
		{"abcdef", 4, "abc…", "abc…"},
		{"日本", 5, "日本 ", " 日本"},
		{"a\x1bb", 3, "a?b", "a?b"},
	}
	for _, c := range cases {
		if got := Pad(c.s, c.w); got != c.left {
			t.Errorf("Pad(%q, %d) = %q, want %q", c.s, c.w, got, c.left)
		}
		if got := PadLeft(c.s, c.w); got != c.right {
			t.Errorf("PadLeft(%q, %d) = %q, want %q", c.s, c.w, got, c.right)
		}
	}
}

func TestTruncLeft(t *testing.T) {
	cases := []struct {
		s    string
		w    int
		want string
	}{
		{"/home/me/sites/blog/", 30, "/home/me/sites/blog/"},
		{"/home/me/sites/blog/", 10, "…tes/blog/"},
		{"/a/b", 1, "/a/b"}, // too narrow to cut sensibly
	}
	for _, c := range cases {
		if got := TruncLeft(c.s, c.w); got != c.want {
			t.Errorf("TruncLeft(%q, %d) = %q, want %q", c.s, c.w, got, c.want)
		}
	}
}
