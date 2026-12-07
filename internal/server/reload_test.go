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
	worker := get(t, s, "GET", workerScript+"?v=1")
	if worker.Code != 200 || !strings.HasPrefix(worker.Header().Get("Content-Type"), "text/javascript") ||
		!strings.Contains(body(t, worker), ReloadEvents) {
		t.Errorf("worker: %d %q", worker.Code, worker.Header().Get("Content-Type"))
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

	// A file sent for several URLs (/ and /index.html, or --spa routes)
	// is reported under each, so every page showing it reloads.
	idx := filepath.Join(dir, "index.html")
	testutil.WriteFiles(t, dir, map[string]string{"index.html": "x"})
	for _, u := range []string{"/", "/index.html", "/"} {
		rl.track(idx, u)
	}
	if got := rl.urls[idx]; strings.Join(got, " ") != "/index.html /" {
		t.Errorf("URLs for index.html = %q, want each once, newest last", got)
	}
	os.Chtimes(idx, later.Add(time.Minute), later.Add(time.Minute))
	if c := rl.changes(); strings.Join(c, " ") != "/index.html /" {
		t.Errorf("changes = %q, want both URLs of index.html", c)
	}
	for i := 0; i < maxURLs+5; i++ {
		rl.track(idx, "/route/"+string(rune('a'+i)))
	}
	if n := len(rl.urls[idx]); n != maxURLs {
		t.Errorf("kept %d URLs for one file, want %d", n, maxURLs)
	}

	// Past the cap, the oldest file is dropped.
	for i := 0; i < maxWatched+5; i++ {
		rl.track(filepath.Join(dir, "f", string(rune('a'+i%26))+string(rune(i))), "/x")
	}
	if len(rl.files) != maxWatched || len(rl.order) != maxWatched || len(rl.urls) != maxWatched {
		t.Errorf("watching %d files (%d in order, %d with URLs), want %d", len(rl.files), len(rl.order), len(rl.urls), maxWatched)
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
	told := make(chan []string, 10)
	s.Reload.OnChange = func(paths []string) { told <- paths }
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
		named := false // data for a named event (ks-stream), not a change
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "event: ") {
				named = true
			} else if data, ok := strings.CutPrefix(line, "data: "); ok && !named {
				events <- data
			} else if line == "" {
				named = false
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
	select {
	case paths := <-told:
		if len(paths) != 1 || paths[0] != "/site.css" {
			t.Errorf("OnChange got %q, want the stylesheet", paths)
		}
	case <-time.After(time.Second):
		t.Error("OnChange wasn't called")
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

// Each stream says how many pages it carries; ks adds them up, and a late
// report can't undo a newer one.
func TestPagesListening(t *testing.T) {
	s := New(t.TempDir(), false)
	s.Reload = NewReloader()
	calls := make(chan struct{}, 100)
	s.Reload.OnPages = func() { calls <- struct{}{} }
	ts := httptest.NewServer(s)
	defer ts.Close()
	defer s.Close()

	resp, err := http.Get(ts.URL + ReloadEvents)
	if err != nil {
		t.Fatal(err)
	}
	sc := bufio.NewScanner(resp.Body)
	id := ""
	for id == "" && sc.Scan() {
		if sc.Text() == "event: ks-stream" && sc.Scan() {
			id, _ = strings.CutPrefix(sc.Text(), "data: ")
		}
	}
	if id == "" {
		t.Fatal("the stream didn't say its number")
	}
	if n := s.Reload.Pages(); n != 1 {
		t.Errorf("a stream that hasn't reported counts %d pages, want 1", n)
	}
	report := func(n, seq string) int {
		t.Helper()
		r, err := http.Get(ts.URL + pagesReport + "?stream=" + id + "&n=" + n + "&seq=" + seq)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	if code := report("3", "1"); code != http.StatusNoContent {
		t.Errorf("report: %d", code)
	}
	if n := s.Reload.Pages(); n != 3 {
		t.Errorf("after a report of 3: %d pages", n)
	}
	report("5", "1") // late: numbered no higher than the last
	if n := s.Reload.Pages(); n != 3 {
		t.Errorf("a late report changed the count to %d", n)
	}
	report("0", "2")
	if n := s.Reload.Pages(); n != 0 {
		t.Errorf("after a report of 0: %d pages", n)
	}
	if code := report("x", "9"); code != http.StatusBadRequest {
		t.Errorf("a bad report: %d", code)
	}

	report("2", "3")
	if n := s.Reload.Pages(); n != 2 {
		t.Errorf("after a report of 2: %d pages", n)
	}
	for len(calls) > 0 { // drain: the next call is the stream closing
		<-calls
	}
	resp.Body.Close() // the browser goes
	select {
	case <-calls:
	case <-time.After(2 * time.Second):
		t.Fatal("OnPages wasn't called when the stream closed")
	}
	if n := s.Reload.Pages(); n != 0 {
		t.Errorf("after the stream closed: %d pages", n)
	}
}
