// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/colboycolinmeeks/kooperserver/internal/server"
	"github.com/colboycolinmeeks/kooperserver/internal/testutil"
	"github.com/colboycolinmeeks/kooperserver/internal/version"
)

// testModel browses a temporary site, serving nothing (as ks does when run
// with no argument), and records the URLs it would open.
func testModel(t *testing.T, files map[string]string) (model, string, *[]string) {
	t.Helper()
	dir := t.TempDir()
	testutil.WriteFiles(t, dir, files)
	opened := &[]string{}
	m := newModel(server.New("", false), "http://h:1", dir, blueTheme())
	m.open = func(u string) error { *opened = append(*opened, u); return nil }
	m.home = ""
	m.width, m.height = 100, 30
	return m, dir, opened
}

func press(m model, keys ...string) model {
	for _, k := range keys {
		var msg tea.KeyMsg
		switch k {
		case "enter":
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		case "left":
			msg = tea.KeyMsg{Type: tea.KeyLeft}
		case "right":
			msg = tea.KeyMsg{Type: tea.KeyRight}
		case "up":
			msg = tea.KeyMsg{Type: tea.KeyUp}
		case "down":
			msg = tea.KeyMsg{Type: tea.KeyDown}
		case "esc":
			msg = tea.KeyMsg{Type: tea.KeyEsc}
		case "backspace":
			msg = tea.KeyMsg{Type: tea.KeyBackspace}
		default:
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		m = apply(m, msg)
	}
	return m
}

// apply sends msg to m, then runs any command it returns (folder reads,
// which happen in the background in ks) and sends back the result, as
// Bubble Tea would.
func apply(m model, msg tea.Msg) model {
	next, cmd := m.Update(msg)
	m = next.(model)
	for cmd != nil {
		next, cmd = m.Update(cmd())
		m = next.(model)
	}
	return m
}

func fileNames(m model) string {
	var names []string
	for _, e := range m.files {
		names = append(names, e.Name)
	}
	return strings.Join(names, " ")
}

func last(opened *[]string) string {
	if len(*opened) == 0 {
		return ""
	}
	return (*opened)[len(*opened)-1]
}

var site = map[string]string{
	"index.html":       "home",
	"about.html":       "about",
	"css/site.css":     "",
	"docs/a/page.html": "",
	"docs/b/":          "",
	".git/config":      "",
}

func TestStartsBrowsingWithoutServing(t *testing.T) {
	m, _, opened := testModel(t, site)
	if got, want := fileNames(m), "css docs about.html index.html"; got != want {
		t.Errorf("files = %q, want %q", got, want)
	}
	if m.srv.Root() != "" || len(*opened) != 0 {
		t.Errorf("serving %q and opened %q before anything was asked for", m.srv.Root(), *opened)
	}
	if !strings.Contains(m.View(), "not serving anything") {
		t.Error("the title doesn't say nothing is served")
	}
}

func TestBrowsingNeverServes(t *testing.T) {
	m, _, opened := testModel(t, site)
	// Into docs, into a, back out, above the start, back down, home-less ~.
	m = press(m, "down", "enter", "enter", "left", "left", "left", "u", "right", "j", "l", "~", "r")
	if m.srv.Root() != "" || len(*opened) != 0 {
		t.Errorf("browsing served %q and opened %q", m.srv.Root(), *opened)
	}
}

func TestEnterAndBack(t *testing.T) {
	m, dir, _ := testModel(t, site)
	m = press(m, "down", "enter") // docs
	if m.dir != filepath.Join(dir, "docs") || fileNames(m) != "a b" {
		t.Fatalf("in %q with %q", m.dir, fileNames(m))
	}
	m = press(m, "left")
	if e, _ := m.selFile(); m.dir != dir || e.Name != "docs" {
		t.Errorf("back in %q on %q, want %q on docs", m.dir, e.Name, dir)
	}
	// Above where ks started, with the cursor on the folder we came from.
	m = press(m, "left")
	if e, _ := m.selFile(); m.dir != filepath.Dir(dir) || e.Name != filepath.Base(dir) {
		t.Errorf("above the start: in %q on %q", m.dir, e.Name)
	}
}

func TestEnterOnFileServesItsFolder(t *testing.T) {
	m, dir, opened := testModel(t, site)
	// css, docs, about.html, index.html.
	m = press(m, "down", "down", "enter")
	if m.srv.Root() != dir {
		t.Fatalf("serving %q, want %q", m.srv.Root(), dir)
	}
	if got := last(opened); got != "http://h:1/about.html" {
		t.Fatalf("opened %q", got)
	}
	// A file deeper in the served folder opens without changing what's served.
	m = press(m, "g", "down", "enter", "enter", "enter")
	if m.srv.Root() != dir {
		t.Errorf("serving changed to %q", m.srv.Root())
	}
	if got := last(opened); got != "http://h:1/docs/a/page.html" {
		t.Errorf("opened %q", got)
	}
	if !strings.Contains(m.View(), "● inside the served folder") {
		t.Error("the location line doesn't say it is inside the served folder")
	}
}

func TestServeKey(t *testing.T) {
	m, dir, opened := testModel(t, site)
	m = press(m, "down", "enter") // into docs: still nothing served
	if m.srv.Root() != "" {
		t.Fatal("going into a folder served it")
	}
	m = press(m, "s")
	if m.srv.Root() != filepath.Join(dir, "docs") || last(opened) != "http://h:1/" {
		t.Fatalf("s served %q and opened %q", m.srv.Root(), last(opened))
	}
	m = press(m, "left") // the docs row is marked as served
	if !strings.Contains(m.View(), "docs/") || !strings.Contains(m.View(), "● served") {
		t.Error("the list doesn't mark the served folder")
	}
	// A file outside the served folder: opening it serves its folder,
	// after a second press, since that replaces the site being served.
	m = press(m, "down", "enter", "enter") // cursor was on docs; about.html
	if m.srv.Root() != dir || last(opened) != "http://h:1/about.html" {
		t.Errorf("serving %q, opened %q", m.srv.Root(), last(opened))
	}
	m = press(m, "x")
	if m.srv.Root() != "" {
		t.Error("x didn't stop serving")
	}
	// With -n, s serves but doesn't open the browser.
	m.autoOpen = false
	n := len(*opened)
	m = press(m, "s")
	if m.srv.Root() != dir || len(*opened) != n {
		t.Errorf("with -n: serving %q, opened %q", m.srv.Root(), *opened)
	}
}

func TestOpenFolder(t *testing.T) {
	m, dir, opened := testModel(t, site)
	m = press(m, "down", "o") // o on docs serves it and opens it
	if m.srv.Root() != filepath.Join(dir, "docs") || last(opened) != "http://h:1/" {
		t.Errorf("serving %q, opened %q", m.srv.Root(), last(opened))
	}
	m = press(m, "enter", "o") // a folder inside it opens by its URL
	if m.srv.Root() != filepath.Join(dir, "docs") || last(opened) != "http://h:1/a/" {
		t.Errorf("serving %q, opened %q", m.srv.Root(), last(opened))
	}
}

func TestUnreadableFolderStaysPut(t *testing.T) {
	m, dir, _ := testModel(t, site)
	m = apply(m, m.chdir(filepath.Join(dir, "missing"), "")())
	if m.dir != dir || !m.flashErr {
		t.Errorf("in %q, flash %q", m.dir, m.flash)
	}
}

func TestHiddenToggle(t *testing.T) {
	m, _, _ := testModel(t, site)
	if strings.Contains(fileNames(m), ".git") {
		t.Fatal(".git shown while hidden files are off")
	}
	m = press(m, "a")
	if !strings.Contains(fileNames(m), ".git") || !m.srv.ShowHidden() {
		t.Error("a didn't show and serve hidden files")
	}
}

func TestSelectFileAndRefresh(t *testing.T) {
	m, dir, _ := testModel(t, site)
	m.selectFile(filepath.Join(dir, "docs", "a", "page.html"))
	if e, _ := m.selFile(); m.dir != filepath.Join(dir, "docs", "a") || e.Name != "page.html" {
		t.Fatalf("in %q on %q", m.dir, e.Name)
	}
	testutil.WriteFiles(t, filepath.Join(dir, "docs", "a"), map[string]string{"new.html": ""})
	m = press(m, "r")
	if got := fileNames(m); got != "new.html page.html" {
		t.Errorf("after refresh files = %q", got)
	}
	if e, _ := m.selFile(); e.Name != "page.html" {
		t.Errorf("refresh moved the cursor to %q", e.Name)
	}
}

func TestViewFitsTheWindow(t *testing.T) {
	m, dir, _ := testModel(t, site)
	m.lastReq = &server.RequestLog{Method: "GET", Path: "/x\x1b[2J", Status: 404}
	for _, size := range [][2]int{{100, 30}, {40, 10}, {20, 5}} {
		m.width, m.height = size[0], size[1]
		m.clamp()
		lines := strings.Split(m.View(), "\n")
		if len(lines) != max(size[1], 9) {
			t.Errorf("%dx%d: %d lines", size[0], size[1], len(lines))
		}
		if strings.Contains(m.View(), "\x1b[2J") {
			t.Error("a control sequence from a request reached the screen")
		}
	}
	m.width, m.height = 100, 30
	m.home = filepath.Dir(dir) // so the served path is short enough to fit
	m.serve(dir)
	if v := m.View(); !strings.Contains(v, "http://h:1/") || !strings.Contains(v, "default page index.html") {
		t.Error("title doesn't show the URL and the default page")
	}
}

func TestBroadFolderNeedsConfirmation(t *testing.T) {
	m, dir, opened := testModel(t, site)
	m.home = dir // pretend the site folder is the home folder

	m = press(m, "s")
	if m.srv.Root() != "" || !strings.Contains(m.flash, "Press s again") {
		t.Fatalf("first s: serving %q, flash %q", m.srv.Root(), m.flash)
	}
	m = press(m, "s")
	if m.srv.Root() != dir {
		t.Fatalf("second s didn't serve: %q", m.srv.Root())
	}
	if !strings.Contains(m.View(), "⚠ everything below it") {
		t.Error("the title doesn't warn while the home folder is served")
	}

	// Another key in between cancels it.
	m = press(m, "x", "s", "down", "s")
	if m.srv.Root() != "" {
		t.Errorf("s, down, s served %q", m.srv.Root())
	}

	// enter on a file in the home folder: twice too. css, docs, about.html.
	m = press(m, "g", "down", "down", "enter")
	if m.srv.Root() != "" || len(*opened) != 1 {
		t.Fatalf("first enter: serving %q, opened %q", m.srv.Root(), *opened)
	}
	m = press(m, "enter")
	if m.srv.Root() != dir || last(opened) != "http://h:1/about.html" {
		t.Errorf("second enter: serving %q, opened %q", m.srv.Root(), last(opened))
	}

	// A folder inside home is an ordinary site: once is enough.
	m = press(m, "x", "g", "down", "enter", "s")
	if m.srv.Root() != filepath.Join(dir, "docs") {
		t.Errorf("serving a subfolder took confirmation: %q", m.srv.Root())
	}
}

func TestBroadFolder(t *testing.T) {
	home := filepath.FromSlash("/Users/me")
	for p, want := range map[string]bool{
		filepath.FromSlash("/"):      true,
		filepath.FromSlash("/Users"): true,
		home:                         true,
		filepath.Join(home, "sites"): false,
		filepath.FromSlash("/Users/someone-else"): false,
		filepath.FromSlash("/var/www"):            false,
	} {
		if got := server.BroadFolder(p, home); got != want {
			t.Errorf("broadFolder(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestFoldersAreReadInTheBackground(t *testing.T) {
	m, dir, _ := testModel(t, site)
	// Going into docs starts a read; until it is done, the current folder
	// stays on screen and the location line says what is being read.
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	m = next.(model)
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(model)
	if cmd == nil {
		t.Fatal("enter on a folder didn't start a read")
	}
	if m.dir != dir || !strings.Contains(m.View(), "reading") {
		t.Errorf("while reading: in %q, view says reading: %v", m.dir, strings.Contains(m.View(), "reading"))
	}
	m = apply(m, cmd())
	if m.dir != filepath.Join(dir, "docs") || m.reading != "" || strings.Contains(m.View(), "reading") {
		t.Errorf("after the read: in %q, reading %q", m.dir, m.reading)
	}
}

func TestStaleReadIsDropped(t *testing.T) {
	m, dir, _ := testModel(t, site)
	slow := m.chdir(filepath.Join(dir, "docs"), "") // e.g. a slow network folder
	fast := m.chdir(filepath.Join(dir, "css"), "")  // the user moved on
	m = apply(m, fast())
	m = apply(m, slow()) // arrives late
	if m.dir != filepath.Join(dir, "css") {
		t.Errorf("a late, older read replaced the newer one: in %q", m.dir)
	}
}

func TestLinksOutsideServedFolder(t *testing.T) {
	m, dir, opened := testModel(t, site)
	outside := t.TempDir()
	testutil.WriteFiles(t, outside, map[string]string{"shared/logo.svg": ""})
	if err := os.Symlink(filepath.Join(outside, "shared"), filepath.Join(dir, "assets")); err != nil {
		t.Skip("symlinks not supported:", err)
	}
	m.serve(dir)
	m = press(m, "r", "g") // assets, css, docs, about.html, index.html
	if e, _ := m.selFile(); e.Name != "assets" || !e.Link {
		t.Fatalf("cursor on %+v", e)
	}
	v := m.View()
	if !strings.Contains(v, "assets/ → ") || !strings.Contains(v, string(filepath.Separator)+"shared") {
		t.Error("the list doesn't show where the link goes")
	}
	if !strings.Contains(v, "--follow-links") || strings.Contains(v, "http://h:1/assets/") {
		t.Error("the info line offers a URL the server won't serve")
	}

	// o refuses rather than swapping the site out.
	m = press(m, "o")
	if m.srv.Root() != dir || len(*opened) != 0 || !strings.Contains(m.flash, "--follow-links") {
		t.Errorf("o on the link: serving %q, opened %q, flash %q", m.srv.Root(), *opened, m.flash)
	}
	// Browsing into it is fine; opening a file there refuses too.
	m = press(m, "enter")
	if !strings.Contains(m.View(), "not served: reached through a link") {
		t.Error("the location line doesn't say the folder isn't served")
	}
	m = press(m, "enter")
	if m.srv.Root() != dir || len(*opened) != 0 {
		t.Errorf("enter on a file behind the link: serving %q, opened %q", m.srv.Root(), *opened)
	}

	// With --follow-links it is part of the site.
	m.srv.FollowLinks = true
	m = press(m, "enter")
	if m.srv.Root() != dir || last(opened) != "http://h:1/assets/logo.svg" {
		t.Errorf("--follow-links: serving %q, opened %q", m.srv.Root(), last(opened))
	}
}

func TestOpeningOutsideTheSiteConfirmsTheSwitch(t *testing.T) {
	m, dir, opened := testModel(t, site)
	m.home = filepath.Dir(dir) // short paths, so the hints fit on screen
	docs := filepath.Join(dir, "docs")
	m = press(m, "down", "enter", "s") // serve docs
	if m.srv.Root() != docs {
		t.Fatalf("serving %q", m.srv.Root())
	}
	n := len(*opened)

	// Back up: about.html is outside docs. The hint warns; enter asks first.
	m = press(m, "left", "down") // cursor was on docs; now about.html
	if v := m.View(); !strings.Contains(v, "instead of") || !strings.Contains(v, "press it twice") {
		t.Error("the hint doesn't say the site would be replaced")
	}
	m = press(m, "enter")
	if m.srv.Root() != docs || len(*opened) != n || !strings.Contains(m.flash, "Press enter again to switch") {
		t.Fatalf("first enter: serving %q, opened %q, flash %q", m.srv.Root(), *opened, m.flash)
	}
	m = press(m, "enter")
	if m.srv.Root() != dir || last(opened) != "http://h:1/about.html" {
		t.Fatalf("second enter: serving %q, opened %q", m.srv.Root(), last(opened))
	}
	if !strings.Contains(m.flash, "instead of") {
		t.Errorf("flash doesn't say what it replaced: %q", m.flash)
	}

	// o on a folder outside the site: twice as well. A key between cancels.
	m = press(m, "x", "g", "down", "enter", "s", "left") // serve docs again, back up
	m = press(m, "up", "o", "down", "up", "o")           // css: o, move, o
	if m.srv.Root() != docs {
		t.Errorf("o, move, o switched to %q", m.srv.Root())
	}

	// s names the folder, so it switches at once.
	m = press(m, "s")
	if m.srv.Root() != dir || !strings.Contains(m.flash, "instead of") {
		t.Errorf("s: serving %q, flash %q", m.srv.Root(), m.flash)
	}
}

func TestFailedRequestsStayOnScreen(t *testing.T) {
	m, dir, _ := testModel(t, site)
	m.home = filepath.Dir(dir)
	m.serve(dir)
	m.flash = ""
	req := func(path string, status int) {
		m = apply(m, RequestMsg{When: time.Now(), Method: "GET", Path: path, Status: status})
	}
	req("/css/missing.css", 404)
	req("/favicon.ico", 404) // browsers ask for it themselves: not a failure
	req("/js/broken.js", 500)
	req("/index.html", 200)
	req("/img/a.png", 304)

	v := m.View()
	if !strings.Contains(v, "Failed: ") || !strings.Contains(v, "/js/broken.js 500") {
		t.Error("the latest failure isn't on screen after later successful requests")
	}
	if !strings.Contains(v, "and 1 more since your last key") {
		t.Error("the other failure isn't counted")
	}
	if !strings.Contains(v, " 2 failed ") {
		t.Error("the title doesn't count failures")
	}

	m = press(m, "j") // seen: the line goes, the count stays
	if v := m.View(); strings.Contains(v, "Failed: ") || !strings.Contains(v, " 2 failed ") {
		t.Error("after a key: the failure line should go and the count stay")
	}

	// A failure behind an error message (a confirmation) isn't lost.
	m.setFlash("Serve all of ~?", true)
	req("/late.css", 404)
	m = press(m, "j")
	if !strings.Contains(m.View(), "/late.css 404") {
		t.Error("a failure hidden behind an error message was dismissed unseen")
	}

	// Serving another folder starts the count again.
	m = press(m, "g", "down", "enter", "s") // docs
	if m.srv.Root() != filepath.Join(dir, "docs") {
		t.Fatalf("serving %q", m.srv.Root())
	}
	if strings.Contains(m.View(), "failed ") {
		t.Error("the failure count carried over to another folder")
	}
}

func TestFilter(t *testing.T) {
	m, _, _ := testModel(t, site)
	m = press(m, "/", "o") // css docs about.html index.html → docs, about.html
	if !m.filtering || fileNames(m) != "docs about.html" {
		t.Fatalf("filtering %v, files %q", m.filtering, fileNames(m))
	}
	if !strings.Contains(m.View(), "2 of 4") {
		t.Error("the filter prompt doesn't count matches")
	}
	m = press(m, "c") // "oc": docs only; keys go to the filter, not the commands
	if fileNames(m) != "docs" || m.theme.Name != "blue" {
		t.Errorf("files %q, theme %q", fileNames(m), m.theme.Name)
	}
	m = press(m, "enter") // keep it
	if m.filtering || m.filter != "oc" || !strings.Contains(m.View(), `filter "oc": 1 of 4`) {
		t.Errorf("after enter: filtering %v, filter %q", m.filtering, m.filter)
	}
	m = press(m, "esc")
	if m.filter != "" || fileNames(m) != "css docs about.html index.html" {
		t.Errorf("esc: filter %q, files %q", m.filter, fileNames(m))
	}

	// No match, and the filter is case-insensitive.
	m = press(m, "/", "Z", "Z")
	if len(m.files) != 0 || !strings.Contains(m.View(), `Nothing here matches "ZZ"`) {
		t.Errorf("files %q", fileNames(m))
	}
	m = press(m, "esc", "/", "D", "O", "C", "enter")
	if fileNames(m) != "docs" {
		t.Errorf("case: files %q", fileNames(m))
	}
	// Going into another folder clears it.
	m = press(m, "enter")
	if m.filter != "" || fileNames(m) != "a b" {
		t.Errorf("in docs: filter %q, files %q", m.filter, fileNames(m))
	}
}

func TestRequestLog(t *testing.T) {
	m, dir, _ := testModel(t, site)
	m.serve(dir)
	for i, p := range []string{"/", "/site.css", "/missing.js", "/logo.png"} {
		status := 200
		if p == "/missing.js" {
			status = 404
		}
		m = apply(m, RequestMsg{When: time.Now().Add(time.Duration(i) * time.Second), Method: "GET", Path: p, Status: status})
	}
	m = press(m, "L")
	v := m.View()
	if !m.showLog || !strings.Contains(v, "Requests: the last 4") {
		t.Fatal("L didn't show the log")
	}
	if strings.Index(v, "/logo.png") > strings.Index(v, "/site.css") {
		t.Error("the log isn't newest first")
	}
	if strings.Contains(v, "Failed: ") {
		t.Error("the failure line should go: the log shows it")
	}
	m = press(m, "f")
	if rows := m.logRows(); len(rows) != 1 || rows[0].Path != "/missing.js" || !strings.Contains(m.View(), "Failed requests: 1 of the last 4") {
		t.Errorf("f doesn't show only failures: %v", rows)
	}
	m = press(m, "enter", "s") // keys that act on files do nothing here
	if m.srv.Root() != dir || !m.showLog {
		t.Error("a files key acted while the log was showing")
	}
	m = press(m, "L")
	if m.showLog {
		t.Error("L didn't go back to the files")
	}
}

func TestCopyURL(t *testing.T) {
	m, dir, _ := testModel(t, site)
	var copied []string
	m.copy = func(s string) error { copied = append(copied, s); return nil }
	m = press(m, "y")
	if len(copied) != 0 || !strings.Contains(m.flash, "Not served") {
		t.Fatalf("y with nothing served: copied %q, flash %q", copied, m.flash)
	}
	m.serve(dir)
	m = press(m, "down", "down", "y") // about.html
	if len(copied) != 1 || copied[0] != "http://h:1/about.html" {
		t.Fatalf("copied %q", copied)
	}
	m = press(m, "Y")
	if len(copied) != 1 || !strings.Contains(m.flash, "--host 0.0.0.0") {
		t.Errorf("Y without the network: copied %q, flash %q", copied, m.flash)
	}
	m.netBase = "http://192.168.1.20:8080"
	m = press(m, "Y")
	if last(&copied) != "http://192.168.1.20:8080/about.html" {
		t.Errorf("Y copied %q", last(&copied))
	}
}

// The version is on screen from the start, and w and ? show what's new
// and the help over everything until a closing key.
func TestVersionWhatsNewAndHelp(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteFiles(t, dir, site)
	opened := []string{}
	m := New(Config{Server: server.New("", false), Base: "http://h:1", Dir: dir, Theme: blueTheme()}).(model)
	m.open = func(u string) error { opened = append(opened, u); return nil }
	m.width, m.height = 120, 30
	v := ansi.Strip(m.View())
	if !strings.Contains(v, " ks "+version.Version+" ") {
		t.Errorf("title lacks the version:\n%s", v)
	}
	if !strings.Contains(v, version.AppName+" "+version.String()+" · w what's new · ? help") {
		t.Errorf("start message lacks the version and keys:\n%s", v)
	}

	m = press(m, "w")
	v = ansi.Strip(m.View())
	if !strings.Contains(v, "What's new in "+version.AppName+" "+version.Version) ||
		!strings.Contains(v, "Version "+version.Version+" — "+version.ReleaseName()) {
		t.Errorf("w doesn't show what's new:\n%s", v)
	}
	m = press(m, "s") // keys go to the viewer: nothing is served
	if m.srv.Root() != "" || m.viewer == nil {
		t.Errorf("s in the viewer: served %q, viewer open %v", m.srv.Root(), m.viewer != nil)
	}
	m = press(m, "w") // the same key closes it
	if m.viewer != nil {
		t.Error("w doesn't close what's new")
	}

	m.height = 60 // the whole help, without scrolling
	m = press(m, "?")
	v = ansi.Strip(m.View())
	for _, want := range []string{"Help · " + version.AppName, "Version:     " + version.Version, "what's new", "ks --help"} {
		if !strings.Contains(v, want) {
			t.Errorf("? help lacks %q:\n%s", want, v)
		}
	}
	if strings.ContainsAny(v, "{}") {
		t.Errorf("help shows highlight braces:\n%s", v)
	}
	m = press(m, "esc")
	if m.viewer != nil || !strings.Contains(ansi.Strip(m.View()), "NAME") {
		t.Error("esc doesn't close the help")
	}
	if len(opened) != 0 {
		t.Errorf("opened %q with nothing served", opened)
	}
}

// Started on a folder, the UI opens it in the browser and still says
// which version is running.
func TestStartOpensTheServedFolder(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteFiles(t, dir, site)
	srv := server.New(dir, false)
	// New opens the browser through m.open, which is the real browser
	// until replaced; turn it off instead and check the message.
	m := New(Config{Server: srv, Base: "http://h:1", Dir: dir, Theme: blueTheme(), StartURL: "http://h:1/"}).(model)
	if !strings.Contains(m.flash, version.AppName+" "+version.String()) || !strings.Contains(m.flash, "b opens it") {
		t.Errorf("start message = %q", m.flash)
	}
}

// The bw theme must set no colour at all, foreground or background: the 16
// basic colours are remapped by terminal schemes, and gray, yellow or cyan
// can vanish into the background.
func TestBWThemeHasNoColours(t *testing.T) {
	th := bwTheme()
	v := reflect.ValueOf(th)
	for i := 0; i < v.NumField(); i++ {
		st, ok := v.Field(i).Interface().(lipgloss.Style)
		if !ok {
			continue
		}
		name := v.Type().Field(i).Name
		if _, none := st.GetForeground().(lipgloss.NoColor); !none {
			t.Errorf("bw %s sets a foreground colour", name)
		}
		if _, none := st.GetBackground().(lipgloss.NoColor); !none {
			t.Errorf("bw %s sets a background colour", name)
		}
	}
	// The whole screen, drawn with colours forced on, has no colour codes.
	m, _, _ := testModel(t, site)
	m.theme = th
	defer lipgloss.SetColorProfile(lipgloss.ColorProfile())
	lipgloss.SetColorProfile(termenv.ANSI256)
	if v := m.View(); regexp.MustCompile(`\x1b\[[0-9;]*(3[0-9]|4[0-9]|9[0-7]|10[0-7])[;m]`).MatchString(v) {
		t.Errorf("bw view contains colour codes: %q", v)
	}
}

// The title says whether live reload is listening, and a change says which
// files it told the pages about.
func TestLiveReloadStatus(t *testing.T) {
	m, dir, _ := testModel(t, site)
	m.srv.SetRoot(dir)
	m.width = 200
	if v := m.View(); !strings.Contains(v, "live reload off") {
		t.Error("without live reload, the title doesn't say it's off")
	}
	m.srv.Reload = server.NewReloader()
	if v := m.View(); !strings.Contains(v, "live: no pages open") {
		t.Error("the title doesn't say no pages are listening")
	}

	m = apply(m, ChangeMsg{"/about.html", "/css/site.css"})
	if !strings.Contains(m.View(), "Changed about.html, css/site.css · reloading the pages that use it") {
		t.Errorf("no note of the change: %q", m.flash)
	}
	m = apply(m, ChangeMsg{"/", "/a", "/b", "/c", "/d"})
	if m.flash != "Changed /, a, b and 2 more · reloading the pages that use it" {
		t.Errorf("many changes: %q", m.flash)
	}
	m.setFlash("Could not open the browser", true)
	m = apply(m, ChangeMsg{"/about.html"})
	if m.flash != "Could not open the browser" {
		t.Error("a change replaced an error that hadn't been seen")
	}

	for n, want := range map[int]string{0: "no pages open", 1: "1 page", 7: "7 pages"} {
		if got := PagesText(n); got != want {
			t.Errorf("PagesText(%d) = %q, want %q", n, got, want)
		}
	}
}

// Q shows the network address as a QR code, drawn so that reading the
// characters back gives the code's modules exactly.
func TestQRCode(t *testing.T) {
	m, dir, _ := testModel(t, site)
	m.srv.SetRoot(dir)
	m = press(m, "Q")
	if m.qr != nil || !strings.Contains(m.flash, "start it with --host 0.0.0.0") {
		t.Fatalf("not on the network: qr %v, flash %q", m.qr != nil, m.flash)
	}

	m.netBase = "http://192.168.1.20:1"
	m.width, m.height = 100, 40
	m = press(m, "Q")
	if m.qr == nil {
		t.Fatalf("no QR code: %q", m.flash)
	}
	if !strings.HasPrefix(m.qr.url, "http://192.168.1.20:1/") {
		t.Errorf("the code is for %q, want the network address", m.qr.url)
	}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, m.qr.url) {
		t.Error("the URL isn't shown with the code")
	}

	// Read the code back from the screen: each cell is two modules.
	code := m.qr.code
	var grid [][]bool // light modules
	for _, line := range strings.Split(view, "\n") {
		trimmed := strings.Trim(line, " ")
		if !strings.ContainsAny(trimmed, "█▀▄") {
			continue
		}
		start := strings.IndexAny(line, "█▀▄") // the quiet margin starts the row
		cells := []rune(line[start:])[:code.Size+8]
		top, bottom := make([]bool, len(cells)), make([]bool, len(cells))
		for i, c := range cells {
			top[i] = c == '█' || c == '▀'
			bottom[i] = c == '█' || c == '▄'
		}
		grid = append(grid, top, bottom)
	}
	if len(grid) < code.Size+8 {
		t.Fatalf("read %d rows of modules, want %d", len(grid), code.Size+8)
	}
	for y := 0; y < code.Size+8; y++ {
		for x := 0; x < code.Size+8; x++ {
			cx, cy := x-4, y-4
			want := cx < 0 || cy < 0 || cx >= code.Size || cy >= code.Size || !code.Black(cx, cy)
			if grid[y][x] != want {
				t.Fatalf("module (%d, %d) is light=%v on screen, want %v", x, y, grid[y][x], want)
			}
		}
	}

	m = press(m, "j")
	if m.qr != nil {
		t.Error("a key didn't close the QR code")
	}

	// Too small a window says how big it must be.
	m.height = 10
	m = press(m, "Q")
	if v := ansi.Strip(m.View()); !strings.Contains(v, "Make the window at least") {
		t.Errorf("a window too small for the code: %q", v)
	}

	// Listening on a LAN address of its own also counts as the network.
	m = press(m, "esc")
	m.netBase, m.base = "", "http://192.168.1.20:1"
	if m.networkBase() != "http://192.168.1.20:1" {
		t.Errorf("networkBase with --host on a LAN address: %q", m.networkBase())
	}
	m.base = "http://127.0.0.1:1"
	if m.networkBase() != "" {
		t.Errorf("networkBase on loopback: %q", m.networkBase())
	}
}

// The footer shows whole keys only, as many as fit, and always ends with
// the menu and quit, however narrow the window.
func TestFooterFits(t *testing.T) {
	m, dir, _ := testModel(t, site)
	m.srv.SetRoot(dir)
	for _, w := range []int{30, 44, 60, 80, 120, 200} {
		m.width = w
		f := strings.TrimRight(ansi.Strip(m.footer()), " ")
		if !strings.HasSuffix(f, "m menu  q quit") {
			t.Errorf("width %d: footer %q doesn't end with the menu and quit", w, f)
		}
		if strings.Contains(f, "…") {
			t.Errorf("width %d: footer %q has a key cut off", w, f)
		}
		if w >= 44 && !strings.HasPrefix(f, " enter open  s serve") {
			t.Errorf("width %d: footer %q doesn't start with the most used keys", w, f)
		}
	}
	m.width = 200
	if f := ansi.Strip(m.footer()); !strings.Contains(f, "? help") {
		t.Errorf("a wide footer should have room for help: %q", f)
	}
	m.filtering = true
	if f := ansi.Strip(m.footer()); !strings.Contains(f, "type to filter") || strings.Contains(f, "m menu") {
		t.Errorf("filter footer: %q", f)
	}
}

// m opens a menu of every action; enter or an action's key runs it.
func TestMenu(t *testing.T) {
	m, dir, _ := testModel(t, site)
	m.srv.SetRoot(dir)
	m = press(m, "m")
	if m.menu == nil {
		t.Fatal("m didn't open the menu")
	}
	v := ansi.Strip(m.View())
	for _, want := range []string{"Menu · every action", "▶enter", "show the network address as a QR code", "esc closes"} {
		if !strings.Contains(v, want) {
			t.Errorf("menu lacks %q", want)
		}
	}
	lines := strings.Split(v, "\n")
	if !strings.HasSuffix(strings.TrimRight(lines[len(lines)-1], " "), "q quit") {
		t.Error("the menu covered the footer")
	}

	// Move to refresh and run it with enter.
	for m.menu != nil && menuItems[m.menu.cur].key != "r" {
		m = press(m, "down")
	}
	m = press(m, "enter")
	if m.menu != nil || m.flash != "Refreshed" {
		t.Errorf("enter on refresh: menu %v, flash %q", m.menu != nil, m.flash)
	}

	// An action's own key runs it at once.
	m = press(m, "m", "w")
	if m.menu != nil || m.viewer == nil || !strings.Contains(m.viewer.title, "What's new") {
		t.Error("w in the menu didn't open What's new")
	}
	m = press(m, "esc", "m", "z") // not an action: stays open
	if m.menu == nil {
		t.Error("a key that isn't an action closed the menu")
	}
	m = press(m, "esc")
	if m.menu != nil {
		t.Error("esc didn't close the menu")
	}

	// In a short window it scrolls, and says where it is.
	m.height = 14
	m = press(m, "m", "G")
	v = ansi.Strip(m.View())
	if !strings.Contains(v, "▶q") || !strings.Contains(v, fmt.Sprintf("of %d", len(menuItems))) {
		t.Errorf("a short menu at its end:\n%s", v)
	}
	m = press(m, "esc")

	// The menu and the help list the same keys.
	help := strings.Join(helpLines(), "\n")
	for _, it := range menuItems {
		if !strings.Contains(help, "{"+it.key+"}") {
			t.Errorf("the menu has %q, which the help doesn't", it.key)
		}
	}
}

func TestWrapLine(t *testing.T) {
	cases := []struct {
		in    string
		width int
		want  []string
	}{
		{"short", 20, []string{"short"}},
		{"{--proxy} is long", 14, []string{"{--proxy} is", "long"}}, // braces don't count
		{"  • one two three four", 12, []string{"  • one two", "    three", "    four"}},
		{"  plain words here", 10, []string{"  plain", "  words", "  here"}},
		{"a {b c d} e", 4, []string{"a {b}", "{c d}", "e"}}, // a highlight over a break
		{"averyveryverylongword x", 5, []string{"averyveryverylongword", "x"}},
	}
	for _, c := range cases {
		if got := wrapLine(c.in, c.width); !reflect.DeepEqual(got, c.want) {
			t.Errorf("wrapLine(%q, %d) = %q, want %q", c.in, c.width, got, c.want)
		}
	}
}

// What's new and help wrap to the window: nothing is cut off.
func TestViewerWraps(t *testing.T) {
	m, _, _ := testModel(t, site)
	for _, key := range []string{"w", "?"} {
		for _, w := range []int{50, 80} {
			m.width, m.height = w, 400
			m = press(m, key)
			for _, l := range strings.Split(ansi.Strip(m.View()), "\n") {
				if strings.Contains(l, "…") {
					t.Errorf("%s at width %d: a line is cut off: %q", key, w, l)
				}
			}
			m = press(m, "esc")
		}
	}

	// Scrolling counts wrapped lines: the end shows the last one.
	m.width, m.height = 50, 12
	m = press(m, "w", "G")
	v := ansi.Strip(m.View())
	lines := strings.Split(v, "\n")
	footer := lines[len(lines)-1]
	total := len(m.viewerLines())
	if !strings.Contains(footer, fmt.Sprintf("of %d", total)) || !strings.Contains(footer, fmt.Sprintf("–%d of", total)) {
		t.Errorf("at the end, the footer says %q; want the last of %d lines shown", footer, total)
	}
}
