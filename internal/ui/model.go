// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package ui is the Bubble Tea terminal UI of ks: browsing folders,
// choosing what to serve, and showing the requests the server answers.
package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/colboycolinmeeks/kooperserver/internal/desktop"
	"github.com/colboycolinmeeks/kooperserver/internal/server"
	"github.com/colboycolinmeeks/kooperserver/internal/version"
)

// Browsing and serving are separate. The list shows whatever folder you
// browse to, anywhere on disk; the server serves only the folder you ask
// it to, with s, or by opening something that isn't served yet. Moving
// around never changes what is served.

// RequestMsg reports a request the server answered. Send one to the
// program for every request.
type RequestMsg server.RequestLog

// PagesMsg says the number of pages listening for live reload may have
// changed: send one each time the server's Reloader calls OnPages. The
// title shows the number.
type PagesMsg struct{}

// ChangeMsg reports files that changed, as URL paths, when live reload
// tells the pages: send one each time the Reloader calls OnChange.
type ChangeMsg []string

// Config is what the UI needs to start.
type Config struct {
	Server     *server.Server
	Base       string // the server's URL, without a trailing slash
	Dir        string // the folder to start browsing
	Theme      Theme
	ListenNote string // shown in the title, e.g. "on your network: http://…/"
	NetBase    string // the URL on the local network, if listening there
	AutoOpen   bool   // open the browser when s starts serving a folder
	StartFile  string // a file named on the command line: put the cursor on it
	StartURL   string // the URL to open at once, or "" if nothing is served yet
}

// New returns the UI's Bubble Tea model. If c.StartURL is set and
// c.AutoOpen is on, it opens the browser there.
func New(c Config) tea.Model {
	m := newModel(c.Server, c.Base, c.Dir, c.Theme)
	m.listenNote, m.netBase, m.autoOpen = c.ListenNote, c.NetBase, c.AutoOpen
	if c.StartFile != "" {
		m.selectFile(c.StartFile)
	}
	m.start(c.StartURL)
	return m
}

// start shows the version and what to do first, and opens startURL in the
// browser, if there is one and the browser isn't turned off.
func (m *model) start(startURL string) {
	hello := version.AppName + " " + version.String() + " · w what's new · ? help · "
	for _, p := range m.srv.Proxies {
		hello += "proxying " + p.String() + " · "
	}
	switch root := m.srv.Root(); {
	case root == "":
		m.setFlash(hello+"Nothing is served yet: find your folder and press s, or enter on a file", false)
	case !m.autoOpen:
		m.setFlash(hello+"Serving "+m.prettyPath(root)+" · b opens it in the browser", false)
	default:
		m.openURL(startURL, hello)
	}
}

type model struct {
	theme      Theme
	srv        *server.Server
	base       string // server URL, no trailing slash
	listenNote string // shown in the title, e.g. "all interfaces"
	showHidden bool
	autoOpen   bool                   // open the browser when s starts serving a folder
	open       func(url string) error // opens a URL in the browser
	home       string                 // the user's home folder, for ~

	dir      string         // the folder being browsed
	all      []server.Entry // its contents
	files    []server.Entry // those shown: all, or those matching the filter
	filesErr error

	filter    string // only names containing this are shown (/)
	filtering bool   // keys are going to the filter

	reqLog  []server.RequestLog // the latest requests, oldest first (L)
	showLog bool                // the request log is on screen instead of the files
	viewer  *textView           // help (?) or what's new (w), shown over everything; nil if none
	qr      *qrView             // a QR code (Q), shown over everything; nil if none
	menu    *menuState          // the menu of every action (m), over the list; nil if none
	logOff  int                 // its scroll position
	logBad  bool                // it shows only failed requests

	netBase  string                  // the URL on the local network, if listening there
	copy     func(text string) error // puts text on the clipboard
	cur, off int                     // cursor and scroll offset
	gen      int                     // numbers folder reads; only the latest one is used
	reading  string                  // the folder being read in the background, if any

	width, height int
	flash         string
	flashErr      bool
	lastReq       *server.RequestLog

	// Failed requests (see failedRequest): how many since this folder was
	// served, and the latest with how many came since the last key, which
	// stay on screen until a key is pressed.
	failed  int
	failure *server.RequestLog
	unseen  int

	// Serving a broad folder (see server.BroadFolder) takes the same key twice.
	key     string        // the key being handled
	armed   *confirmation // waiting from the previous key
	confirm *confirmation // set by this key
}

// confirmation is a request to serve a broad folder, waiting for its key
// to be pressed again.
type confirmation struct{ key, dir string }

// dirMsg brings the contents of a folder read in the background.
type dirMsg struct {
	gen   int
	dir   string
	keep  string // the entry to put the cursor on
	stay  bool   // on an error, keep showing the current folder
	files []server.Entry
	err   error
}

func newModel(srv *server.Server, base, dir string, theme Theme) model {
	home, _ := os.UserHomeDir()
	m := model{
		theme:      theme,
		srv:        srv,
		base:       base,
		showHidden: srv.ShowHidden(),
		autoOpen:   true,
		open:       desktop.OpenBrowser,
		copy:       desktop.CopyToClipboard,
		home:       home,
		dir:        dir,
		width:      80,
		height:     24,
	}
	m.load("")
	return m
}

func (m model) Init() tea.Cmd { return nil }

// load reads m.dir now, with the cursor on the entry called keep. It is
// only for setting up, before the UI starts; afterwards folders are read
// in the background with readDir.
func (m *model) load(keep string) {
	files, err := server.ListDir(os.DirFS(m.dir), ".", m.showHidden)
	m.show(m.dir, keep, files, err)
}

// show puts a folder's contents on screen, with the cursor on keep.
func (m *model) show(dir, keep string, files []server.Entry, err error) {
	if dir != m.dir {
		m.filter, m.filtering = "", false // names differ in another folder
	}
	m.dir, m.all, m.filesErr = dir, files, err
	m.applyFilter(keep)
}

// applyFilter shows the entries whose names contain the filter, ignoring
// case, with the cursor on keep if it is one of them.
func (m *model) applyFilter(keep string) {
	m.files = m.all
	if m.filter != "" {
		m.files = nil
		f := strings.ToLower(m.filter)
		for _, e := range m.all {
			if strings.Contains(strings.ToLower(e.Name), f) {
				m.files = append(m.files, e)
			}
		}
	}
	m.cur, m.off = 0, 0
	for i, e := range m.files {
		if e.Name == keep {
			m.cur = i
		}
	}
	m.clamp()
}

// readDir reads dir in the background, so a huge folder or a slow network
// disk never freezes the UI; the current folder stays on screen until it
// is done. If another read starts meanwhile, this one's result is dropped.
// stay keeps the current folder on screen if dir can't be read.
func (m *model) readDir(dir, keep string, stay bool) tea.Cmd {
	m.gen++
	m.reading = dir
	gen, hidden := m.gen, m.showHidden
	return func() tea.Msg {
		files, err := server.ListDir(os.DirFS(dir), ".", hidden)
		return dirMsg{gen: gen, dir: dir, keep: keep, stay: stay, files: files, err: err}
	}
}

func (m *model) gotDir(msg dirMsg) {
	if msg.gen != m.gen {
		return // a later read has started
	}
	m.reading = ""
	if msg.err != nil && msg.stay {
		m.setFlash("Can't open "+m.prettyPath(msg.dir)+": "+msg.err.Error(), true)
		return
	}
	m.show(msg.dir, msg.keep, msg.files, msg.err)
}

// chdir browses dir, with the cursor on keep. If dir can't be read, it
// stays where it is and says why.
func (m *model) chdir(dir, keep string) tea.Cmd { return m.readDir(dir, keep, true) }

// reload reads the current folder again, with the cursor on keep.
func (m *model) reload(keep string) tea.Cmd { return m.readDir(m.dir, keep, false) }

// selectFile browses the folder holding the file at path, with the cursor
// on the file. Like load, it is for setting up.
func (m *model) selectFile(path string) {
	m.dir = filepath.Dir(path)
	m.load(filepath.Base(path))
}

// goUp browses the parent folder, with the cursor on the folder it came
// from.
func (m *model) goUp() tea.Cmd {
	parent := filepath.Dir(m.dir)
	if parent == m.dir {
		m.setFlash("Already at the top of the filesystem", false)
		return nil
	}
	return m.chdir(parent, filepath.Base(m.dir))
}

func (m model) selFile() (server.Entry, bool) {
	if m.cur < 0 || m.cur >= len(m.files) {
		return server.Entry{}, false
	}
	return m.files[m.cur], true
}

// prettyPath shortens the home folder to ~.
func (m model) prettyPath(p string) string {
	if m.home != "" && server.Within(m.home, p) {
		rel, _ := filepath.Rel(m.home, p)
		if rel == "." {
			return "~"
		}
		return "~" + string(filepath.Separator) + rel
	}
	return p
}

// urlFor is the URL of p if it is being served, else "". A path behind a
// symlink out of the served folder has none (see server.BehindLink).
func (m model) urlFor(p string, isDir bool) string {
	root := m.srv.Root()
	if root == "" || m.srv.BehindLink(root, p) {
		return ""
	}
	return server.SiteURL(m.base, root, p, isDir)
}

// linkHint explains a path that server.BehindLink holds back.
const linkHint = "start ks with --follow-links to serve through links that lead out of the served folder"

// serve makes dir the folder being served, and reports what it serves.
func (m *model) serve(dir string) {
	prev := m.srv.Root()
	m.srv.SetRoot(dir)
	m.failed = 0 // failures belong to the folder that was served
	what := "no index page, so the browser lists its files"
	if idx := server.FindIndex(os.DirFS(dir), "."); idx != "" {
		what = "default page " + idx
	}
	msg := "Now serving " + m.prettyPath(dir) + " (" + what + ")"
	if prev != "" && prev != dir {
		msg += " instead of " + m.prettyPath(prev)
	}
	m.setFlash(msg, false)
}

// serveFolder serves dir and opens it in the browser, unless the browser
// was turned off with -n.
func (m *model) serveFolder(dir string) {
	if m.srv.Root() == dir {
		m.setFlash("Already serving "+m.prettyPath(dir)+" · b opens it", false)
		return
	}
	if !m.mayServe(dir, false) {
		return
	}
	m.serve(dir)
	if m.autoOpen {
		m.openURL(m.base+"/", m.flash+" · ")
	}
}

// openItem opens p in the browser. If it isn't being served, its folder
// (or p itself, for a folder) is served first: opening something is
// asking for it to be served.
func (m *model) openItem(p string, isDir bool) {
	if m.srv.BehindLink(m.srv.Root(), p) {
		// Serving its folder instead would swap out the site it belongs to.
		m.setFlash(filepath.Base(p)+" isn't served: it's behind a link out of the served folder · "+linkHint, true)
		return
	}
	prefix := ""
	if m.urlFor(p, isDir) == "" {
		dir := p
		if !isDir {
			dir = filepath.Dir(p)
		}
		if m.srv.BehindLink(dir, p) {
			m.setFlash(filepath.Base(p)+" can't be served from "+filepath.Base(dir)+"/: it's a link out of it · "+linkHint, true)
			return
		}
		if !m.mayServe(dir, true) {
			return
		}
		m.serve(dir)
		prefix = m.flash + " · "
	}
	m.openURL(m.urlFor(p, isDir), prefix)
}

// failedRequest reports whether l failed. A missing /favicon.ico doesn't
// count: browsers ask for it by themselves, on every site.
func failedRequest(l server.RequestLog) bool {
	return l.Status >= 400 && !(l.Status == 404 && l.Path == "/favicon.ico")
}

// mayServe reports whether dir can be served now. Two cases take the key
// pressed twice in a row (the first press only explains and arms it):
// a broad folder, and a switch away from the folder being served that the
// user didn't ask for by name (implicit: opening something outside it).
// s, which names the folder, switches at once.
func (m *model) mayServe(dir string, implicit bool) bool {
	root := m.srv.Root()
	var ask, verb string
	switch {
	case server.BroadFolder(dir, m.home):
		ask = fmt.Sprintf("Serve all of %s? That's everything below it, hidden files apart.", m.prettyPath(dir))
		verb = "serve it"
	case implicit && root != "" && root != dir:
		ask = fmt.Sprintf("That means serving %s instead of %s, whose pages will stop loading.",
			m.prettyPath(dir), m.prettyPath(root))
		verb = "switch"
	default:
		return true
	}
	if m.armed != nil && *m.armed == (confirmation{m.key, dir}) {
		return true
	}
	m.confirm = &confirmation{m.key, dir}
	m.setFlash(ask+" Press "+m.key+" again to "+verb+".", true)
	return false
}

func (m *model) openURL(u, prefix string) {
	if err := m.open(u); err != nil {
		m.setFlash(prefix+"Could not open the browser: "+err.Error(), true)
		return
	}
	m.setFlash(prefix+"Opened "+u, false)
}

func (m *model) setFlash(msg string, isErr bool) {
	m.flash, m.flashErr = msg, isErr
}
