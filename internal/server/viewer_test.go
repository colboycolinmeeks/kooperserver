// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/colboycolinmeeks/kooperserver/internal/testutil"
)

func TestViewerForFilesOpenedInATab(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteFiles(t, dir, map[string]string{
		"notes.txt": "hello", "site.css": "a{}", "data.json": "{}", "README": "plain text",
		"page.html": "<body>p</body>", "a b.svg": "<svg/>", "site.zip": "PK\x03\x04",
	})
	s := New(dir, false)
	s.Reload = NewReloader()
	defer s.Close()
	open := func(target, dest string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", target, nil)
		r.Host = "localhost"
		r.Header.Set("Sec-Fetch-Dest", dest)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}

	// Images are shown as an image, everything else in a frame; either
	// way, a change reloads only the file.
	for p, shown := range map[string]string{
		"/notes.txt": "<iframe", "/site.css": "<iframe", "/data.json": "<iframe", "/README": "<iframe",
		"/a%20b.svg?x=1": `<img class="fit"`,
	} {
		w := open(p, "document")
		b := body(t, w)
		if !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") || !strings.Contains(b, reloadTag) ||
			!strings.Contains(b, shown+` src="`+p+`"`) || !strings.Contains(b, "window.__ksReload") {
			t.Errorf("%s opened in a tab: %q %q", p, w.Header().Get("Content-Type"), b)
		}
		if w.Header().Get("Vary") != "Sec-Fetch-Dest" {
			t.Errorf("%s: viewer without Vary", p)
		}
	}
	if b := body(t, open("/notes.txt", "iframe")); b != "hello" {
		t.Errorf("the viewer's frame got %q, want the file", b)
	}
	if b := body(t, get(t, s, "GET", "/notes.txt")); b != "hello" {
		t.Errorf("a request without Sec-Fetch-Dest got %q, want the file", b)
	}
	if b := body(t, open("/site.css", "style")); b != "a{}" {
		t.Errorf("a page's stylesheet got %q", b)
	}
	if b := body(t, open("/site.zip", "document")); b != "PK\x03\x04" {
		t.Errorf("a download got the viewer: %q", b)
	}
	if b := body(t, open("/page.html", "document")); b != "<body>p"+reloadTag+"</body>" {
		t.Errorf("a page got the viewer: %q", b)
	}

	s.Reload = nil
	if b := body(t, open("/notes.txt", "document")); b != "hello" {
		t.Errorf("--no-reload sent the viewer: %q", b)
	}
}
