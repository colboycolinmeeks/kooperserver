// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/colboycolinmeeks/kooperserver/internal/testutil"
)

func TestInjectReload(t *testing.T) {
	cases := map[string]string{
		"<html><body>hi</body></html>":    "<html><body>hi" + reloadTag + "</body></html>",
		"<BODY>hi</BODY>":                 "<BODY>hi" + reloadTag + "</BODY>",
		"no body at all":                  "no body at all" + reloadTag,
		"<body>a</body> <!-- </body> -->": "<body>a</body> <!-- " + reloadTag + "</body> -->",
		"<body>İstanbul ÅÄÖ</body>":       "<body>İstanbul ÅÄÖ" + reloadTag + "</body>",
		"":                                reloadTag,
	}
	for in, want := range cases {
		if got := string(injectReload([]byte(in))); got != want {
			t.Errorf("injectReload(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestReloadScriptInPages(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteFiles(t, dir, map[string]string{
		"index.html": "<body>home</body>", "site.css": "body{}", "empty/": "",
	})
	s := New(dir, false)
	s.Reload = NewReloader()
	defer s.Close()

	page := get(t, s, "GET", "/")
	if b := body(t, page); b != "<body>home"+reloadTag+"</body>" {
		t.Errorf("index page = %q", b)
	}
	if tag := page.Header().Get("ETag"); !strings.HasSuffix(tag, `r"`) {
		t.Errorf("a page with the script has the file's own ETag %q", tag)
	}
	if b := body(t, get(t, s, "GET", "/site.css")); b != "body{}" {
		t.Errorf("a stylesheet was changed: %q", b)
	}
	if b := body(t, get(t, s, "GET", "/empty/")); !strings.Contains(b, reloadTag) {
		t.Error("the folder listing has no reload script")
	}
	js := get(t, s, "GET", reloadScript)
	if js.Code != 200 || !strings.HasPrefix(js.Header().Get("Content-Type"), "text/javascript") {
		t.Errorf("script: %d %q", js.Code, js.Header().Get("Content-Type"))
	}
	if n := s.Requests(); n != 3 {
		t.Errorf("counted %d requests; ks's own shouldn't count", n)
	}
	if w := getHost(t, s, "GET", reloadScript, "attacker.example"); w.Code != http.StatusForbidden {
		t.Errorf("ks's own URLs skip the host check: %d", w.Code)
	}

	// Nothing served: the waiting page listens too, so it turns into the
	// site once one is served.
	s.SetRoot("")
	if b := body(t, get(t, s, "GET", "/")); !strings.Contains(b, reloadTag) {
		t.Error("the nothing-served page has no reload script")
	}

	// --no-reload: files exactly as on disk.
	s2 := New(dir, false)
	if b := body(t, get(t, s2, "GET", "/")); b != "<body>home</body>" {
		t.Errorf("without live reload the page was changed: %q", b)
	}
	if w := get(t, s2, "GET", reloadScript); w.Code != 404 {
		t.Errorf("without live reload, %s answered %d", reloadScript, w.Code)
	}
}

func TestReloaderChanges(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteFiles(t, dir, map[string]string{"a.css": "a", "b.js": "b"})
	rl := NewReloader()
	a, b := filepath.Join(dir, "a.css"), filepath.Join(dir, "b.js")
	rl.track(a, "/a.css")
	rl.track(b, "/b.js")
	if c := rl.changes(); len(c) != 0 {
		t.Fatalf("changes before any edit: %q", c)
	}
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(a, later, later); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(b); err != nil {
		t.Fatal(err)
	}
	c := rl.changes()
	if strings.Join(dedupe(c), " ") != "/a.css /b.js" && strings.Join(dedupe(c), " ") != "/b.js /a.css" {
		t.Errorf("changes = %q, want an edit and a removal", c)
	}
	if c := rl.changes(); len(c) != 0 {
		t.Errorf("the same changes were reported twice: %q", c)
	}

	// Past the cap, the oldest file is dropped.
	for i := 0; i < maxWatched+5; i++ {
		rl.track(filepath.Join(dir, "f", string(rune('a'+i%26))+string(rune(i))), "/x")
	}
	if len(rl.files) != maxWatched || len(rl.order) != maxWatched {
		t.Errorf("watching %d files (%d in order), want %d", len(rl.files), len(rl.order), maxWatched)
	}
}

// The whole loop: a page listens, a file it loaded changes, the page hears.
func TestLiveReloadEndToEnd(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteFiles(t, dir, map[string]string{"index.html": "<body>x</body>", "site.css": "a{}"})
	s := New(dir, false)
	s.Reload = NewReloader()
	s.Reload.interval = 20 * time.Millisecond
	s.Reload.settle = 200 * time.Millisecond
	ts := httptest.NewServer(s)
	defer ts.Close()
	defer s.Close()

	resp, err := http.Get(ts.URL + ReloadEvents)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("events Content-Type %q", ct)
	}
	events := make(chan string, 10)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			if data, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
				events <- data
			}
		}
		close(events)
	}()
	next := func(what string) string {
		t.Helper()
		select {
		case e, ok := <-events:
			if !ok {
				t.Fatalf("%s: the stream ended", what)
			}
			return e
		case <-time.After(3 * time.Second):
			t.Fatalf("%s: no event", what)
		}
		return ""
	}

	for _, p := range []string{"/", "/site.css"} { // what a page would load
		r, err := http.Get(ts.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
	}

	// A burst of saves to the stylesheet: one notice naming it.
	for i := 0; i < 3; i++ {
		later := time.Now().Add(time.Duration(i+1) * time.Minute)
		os.Chtimes(filepath.Join(dir, "site.css"), later, later)
		time.Sleep(30 * time.Millisecond)
	}
	if e := next("stylesheet saved"); e != `["/site.css"]` {
		t.Errorf("event = %s, want the stylesheet", e)
	}

	// Serving something else: every page reloads. On a slow machine the
	// checks can fall between the saves above and split the burst, so skip
	// any further notices for the stylesheet.
	s.SetRoot("")
	for {
		e := next("folder changed")
		if e == `["/site.css"]` {
			continue
		}
		if e != `["*"]` {
			t.Errorf("event = %s, want a full reload", e)
		}
		break
	}

	// Shutting down ends the stream at once.
	s.Close()
	select {
	case _, ok := <-events:
		if ok {
			t.Error("an event after Close")
		}
	case <-time.After(2 * time.Second):
		t.Error("the stream didn't end on Close")
	}
}

func TestSPA(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteFiles(t, dir, map[string]string{"index.html": "app", "main.js": "js", ".env": "secret"})
	s := New(dir, false)
	page := func(target string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", target, nil)
		r.Host = "localhost"
		r.Header.Set("Accept", "text/html,application/xhtml+xml,*/*;q=0.8")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	if w := page("/users/42"); w.Code != 404 {
		t.Errorf("without --spa: %d", w.Code)
	}
	s.SPA = true
	if w := page("/users/42"); w.Code != 200 || body(t, w) != "app" {
		t.Errorf("--spa route: %d %q", w.Code, body(t, w))
	}
	if w := get(t, s, "GET", "/missing.js"); w.Code != 404 {
		t.Errorf("--spa answered a missing script with %d; only pages fall back", w.Code)
	}
	if w := page("/.env"); w.Code != 404 || strings.Contains(body(t, w), "secret") {
		t.Errorf("--spa and a hidden file: %d", w.Code)
	}
	if b := body(t, page("/main.js")); b != "js" {
		t.Errorf("--spa changed a real file: %q", b)
	}
}
