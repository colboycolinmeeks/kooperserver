// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package desktop

import (
	"os"
	"strings"
	"testing"
)

func TestBrowserCommand(t *testing.T) {
	u := "http://127.0.0.1:8080/a&b"
	if got := BrowserCommand("windows", "", u); got[0] != "rundll32" || got[2] != u {
		t.Errorf("windows: %q", got)
	}
	if got := BrowserCommand("darwin", "", u); strings.Join(got, " ") != "open "+u {
		t.Errorf("darwin: %q", got)
	}
	if got := BrowserCommand("linux", "firefox --new-tab", u); strings.Join(got, " ") != "firefox --new-tab "+u {
		t.Errorf("custom: %q", got)
	}
	if got := BrowserCommand("linux", "b --url={url} -x", u); got[1] != "--url="+u || got[2] != "-x" {
		t.Errorf("custom with {url}: %q", got)
	}
}

func TestClipboardCommand(t *testing.T) {
	have := func(names ...string) func(string) (string, error) {
		return func(n string) (string, error) {
			for _, h := range names {
				if h == n {
					return "/usr/bin/" + n, nil
				}
			}
			return "", os.ErrNotExist
		}
	}
	cases := []struct {
		goos    string
		wayland bool
		tools   []string
		want    string
	}{
		{"darwin", false, nil, "pbcopy"},
		{"windows", false, nil, "clip.exe"},
		{"linux", true, []string{"wl-copy", "xclip"}, "wl-copy"},
		{"linux", false, []string{"wl-copy", "xclip"}, "xclip -selection clipboard"},
		{"freebsd", false, []string{"xsel"}, "xsel --clipboard --input"},
		{"linux", false, nil, ""},
	}
	for _, c := range cases {
		args, err := ClipboardCommand(c.goos, c.wayland, have(c.tools...))
		if got := strings.Join(args, " "); got != c.want || (c.want == "") != (err != nil) {
			t.Errorf("%s wayland=%v %v: %q, %v", c.goos, c.wayland, c.tools, got, err)
		}
	}
}
