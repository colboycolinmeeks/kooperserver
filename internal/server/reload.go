// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package server

// Live reload. ks remembers each file it sends, and while a page is
// listening it checks those files a few times a second. When one changes,
// it tells the page, which swaps in changed stylesheets or reloads.
//
// Checking only what the browser loaded, rather than watching the whole
// folder, keeps the cost to the size of the page: a folder with a large
// node_modules costs nothing extra, it needs no file-watching library,
// and it works the same on every system.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/colboycolinmeeks/kooperserver/internal/version"
)

// ReloadPrefix starts the URLs ks keeps for itself.
const ReloadPrefix = "/__ks/"

const (
	ReloadEvents = ReloadPrefix + "events"    // the event stream pages listen to
	reloadScript = ReloadPrefix + "reload.js" // the script added to pages
	workerScript = ReloadPrefix + "worker.js" // the shared worker that listens for them
	pagesReport  = ReloadPrefix + "pages"     // where listeners say how many pages they carry
	reloadTag    = `<script src="` + reloadScript + `"></script>`
)

// The script added to HTML pages.
//
// One connection for every tab: browsers allow only 6 connections to a
// server over HTTP/1.1, and an event stream holds one open for as long as
// the page is open, so with a stream per tab the 7th tab would never load.
// The tabs share one stream through a SharedWorker instead. Where there is
// none (Chrome on Android), or it can't listen, each page opens its own.
//
// A tab acts only on changes to files it loaded: its own URL, and every
// file the browser's Resource Timing says it fetched. Editing one page
// doesn't reload the others. If that record may be incomplete (the
// browser's buffer filled before the script ran, or it has none), every
// change counts.
//
// A change that is only stylesheets the page links to is swapped in
// place, keeping the page's scroll position and state; anything else
// reloads the page, or calls window.__ksReload if the page has one (the
// file viewer, which reloads only the file). "*" (the folder served
// changed) reloads every page.
//
// It says what it does in the browser's console, so a page that doesn't
// reload can be told from one that isn't listening. Each event stream
// starts with its number (a "ks-stream" event), and whoever holds the
// stream reports how many pages it carries to /__ks/pages, so ks can show
// how many pages are listening.
const reloadJS = `(() => {
  if (window.__ks) return;
  window.__ks = true;

  const loaded = new Set();
  const add = (u) => {
    try {
      const url = new URL(u, location.href);
      if (url.origin === location.origin) loaded.add(decodeURIComponent(url.pathname));
    } catch {}
  };
  const nav = performance.getEntriesByType("navigation")[0];
  add(nav ? nav.name : location.href);
  const earlier = performance.getEntriesByType("resource");
  earlier.forEach((e) => add(e.name));
  let everything = earlier.length >= 250 || !window.PerformanceObserver;
  if (!everything) {
    new PerformanceObserver((list) => list.getEntries().forEach((e) => add(e.name))).observe({ type: "resource" });
  }

  const changed = (data) => {
    const paths = JSON.parse(data);
    add(location.href); // the page may have moved with history.pushState
    const mine = everything || paths.includes("*") ? paths : paths.filter((p) => loaded.has(p));
    if (!mine.length) return;
    if (mine.every((p) => /\.css$/i.test(p))) {
      const links = [];
      for (const link of document.querySelectorAll('link[rel~="stylesheet"][href]')) {
        const url = new URL(link.href, location.href);
        if (url.origin === location.origin && mine.includes(decodeURIComponent(url.pathname))) links.push([link, url]);
      }
      const linked = new Set(links.map(([, url]) => decodeURIComponent(url.pathname)));
      if (mine.every((p) => linked.has(p))) {
        swap(mine);
        for (const [link, url] of links) {
          url.searchParams.set("ks", Date.now());
          link.href = url.href;
        }
        return;
      }
    }
    console.info("ks: " + mine.join(", ") + " changed; reloading");
    reload();
  };
  const swap = (mine) => console.info("ks: " + mine.join(", ") + " changed; swapping it in place");
  const reload = () => (window.__ksReload ? window.__ksReload() : location.reload());

  let was = "";
  const state = (s) => {
    if (s === was) return;
    console.info(s === "on" ? (was ? "ks: live reload is back on" : "ks: live reload on") : "ks: lost touch with ks; trying again");
    was = s;
  };

  // EventSource reconnects by itself if ks restarts.
  let alone = false;
  const listenAlone = () => {
    if (alone) return;
    alone = true;
    const events = new EventSource("` + ReloadEvents + `");
    events.onopen = () => state("on");
    events.onerror = () => state("off");
    events.onmessage = (e) => changed(e.data);
    events.addEventListener("ks-stream", (e) => fetch("` + pagesReport + `?stream=" + e.data + "&n=1&seq=1").catch(() => {}));
  };
  if (!window.SharedWorker) return listenAlone();
  let worker;
  try {
    worker = new SharedWorker("` + workerScript + `?v=` + version.Version + `", { name: "ks" });
  } catch {
    return listenAlone();
  }
  worker.onerror = listenAlone;
  const port = worker.port;
  port.onmessage = (e) => {
    const m = e.data;
    if (m === null) return listenAlone();
    if (alone) return;
    if (m.state) state(m.state);
    else changed(m.paths);
  };
  addEventListener("pagehide", () => port.postMessage("bye"));
  addEventListener("pageshow", (e) => e.persisted && port.postMessage("hi"));
})();
`

// The shared worker: one event stream for all the tabs on this server,
// passed on to each, with whether it is connected. Pages say "bye" when
// they go and "hi" when they come back from the back-forward cache; with
// none left, the stream closes. Each time the number changes, it reports
// it to /__ks/pages, numbered so a late report can't undo a newer one.
// null tells a page the worker can't listen, so it should itself.
const workerJS = `const ports = new Set();
let events = null, stream = "", on = false, seq = 0;
const send = (m) => ports.forEach((p) => p.postMessage(m));
const report = () => {
  if (stream) fetch("` + pagesReport + `?stream=" + stream + "&n=" + ports.size + "&seq=" + ++seq).catch(() => {});
};
const update = () => {
  if (ports.size && !events) {
    events = new EventSource("` + ReloadEvents + `");
    events.onopen = () => { on = true; send({ state: "on" }); };
    events.onerror = () => { on = false; send({ state: "off" }); };
    events.onmessage = (e) => send({ paths: e.data });
    events.addEventListener("ks-stream", (e) => { stream = e.data; report(); });
  } else if (!ports.size && events) {
    events.close();
    events = null;
    stream = "";
    on = false;
  } else {
    report();
  }
};
self.onconnect = (e) => {
  const port = e.ports[0];
  if (typeof EventSource !== "function") return port.postMessage(null);
  port.onmessage = (m) => {
    if (m.data === "bye") ports.delete(port);
    else ports.add(port);
    update();
  };
  ports.add(port);
  if (on) port.postMessage({ state: "on" });
  update();
};
`

// maxWatched caps how many files are checked; past it, the oldest is
// dropped. A page that loads more than this is unusual.
const maxWatched = 1000

// maxURLs caps how many URLs are kept for one file; past it, the oldest is
// dropped. A file has more than one when a page is open at two addresses
// (/ and /index.html), or with --spa, at every route the app was opened at.
const maxURLs = 64

// Reloader is live reload: it remembers the files the server sends and
// tells the pages listening when one changes.
type Reloader struct {
	interval time.Duration // how often files are checked
	settle   time.Duration // the longest a burst of changes is held back

	mu      sync.Mutex
	files   map[string]watched  // by absolute path
	urls    map[string][]string // by absolute path: the URL paths it was sent for, oldest first
	order   []string            // paths in the order they were added
	clients map[int]*listener   // the open event streams, by number
	nextID  int
	running bool // the checking loop is running
	done    chan struct{}
	stopped bool

	// OnPages, if set, is called when the number of pages listening may
	// have changed; Pages says how many. Set it before the server starts.
	OnPages func()

	// OnChange, if set, is called with the URL paths of changed files each
	// time the pages are told. Set it before the server starts.
	OnChange func(paths []string)
}

// listener is one open event stream: a page, or a shared worker carrying
// every page on this server in one browser.
type listener struct {
	ch    chan []string
	pages int // how many pages it carries, as last reported; -1 until then
	seq   int // the number of that report
}

// watched is what a file was like when it was sent.
type watched struct {
	mod    time.Time
	size   int64
	exists bool
}

// NewReloader returns a Reloader that checks files four times a second.
func NewReloader() *Reloader {
	return &Reloader{
		interval: 250 * time.Millisecond,
		settle:   time.Second,
		files:    map[string]watched{},
		urls:     map[string][]string{},
		clients:  map[int]*listener{},
		done:     make(chan struct{}),
	}
}

func stat(abs string) watched {
	info, err := os.Stat(abs)
	if err != nil {
		return watched{}
	}
	return watched{mod: info.ModTime(), size: info.Size(), exists: true}
}

// track remembers the file at abs, sent for urlPath, as it is now. Each
// page acts only on changes to the URLs it loaded, so a change is reported
// under every URL the file was sent for.
func (rl *Reloader) track(abs, urlPath string) {
	w := stat(abs)
	rl.mu.Lock()
	defer rl.mu.Unlock()
	if _, ok := rl.files[abs]; !ok {
		if len(rl.order) >= maxWatched {
			delete(rl.files, rl.order[0])
			delete(rl.urls, rl.order[0])
			rl.order = rl.order[1:]
		}
		rl.order = append(rl.order, abs)
	}
	rl.files[abs] = w
	urls := slices.DeleteFunc(rl.urls[abs], func(u string) bool { return u == urlPath })
	if len(urls) >= maxURLs {
		urls = urls[1:]
	}
	rl.urls[abs] = append(urls, urlPath)
}

// reset forgets every file and tells every page to reload: the folder
// being served has changed.
func (rl *Reloader) reset() {
	rl.mu.Lock()
	rl.files, rl.urls, rl.order = map[string]watched{}, map[string][]string{}, nil
	rl.mu.Unlock()
	rl.broadcast([]string{"*"})
}

// stop ends every event stream, so the server can shut down at once.
func (rl *Reloader) stop() {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	if !rl.stopped {
		rl.stopped = true
		close(rl.done)
	}
}

// Pages is how many pages are listening. A stream that hasn't said how
// many pages it carries counts as one.
func (rl *Reloader) Pages() int {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	n := 0
	for _, l := range rl.clients {
		if l.pages < 0 {
			n++
		} else {
			n += l.pages
		}
	}
	return n
}

func (rl *Reloader) pagesChanged() {
	if rl.OnPages != nil {
		rl.OnPages()
	}
}

func (rl *Reloader) broadcast(paths []string) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	for _, l := range rl.clients {
		select {
		case l.ch <- paths:
		default: // that page already has a reload waiting
		}
	}
}

// changes checks every file and returns the URL paths of those that
// changed since they were sent or last checked: every URL each was sent for.
func (rl *Reloader) changes() []string {
	type item struct {
		abs  string
		was  watched
		urls []string
	}
	rl.mu.Lock()
	items := make([]item, 0, len(rl.files))
	for abs, w := range rl.files {
		items = append(items, item{abs, w, slices.Clone(rl.urls[abs])})
	}
	rl.mu.Unlock()

	var changed []string
	now := map[string]watched{}
	for _, it := range items { // stat without holding the lock
		if w := stat(it.abs); w != it.was {
			changed = append(changed, it.urls...)
			now[it.abs] = w
		}
	}
	if len(now) > 0 {
		rl.mu.Lock()
		for abs, w := range now {
			if _, ok := rl.files[abs]; ok { // not dropped meanwhile
				rl.files[abs] = w
			}
		}
		rl.mu.Unlock()
	}
	return changed
}

// loop checks the files while any page is listening. A burst of changes
// (a build writing many files, an editor's save) is held until a check
// finds nothing new, so the page reloads once, but never for longer than
// settle.
func (rl *Reloader) loop() {
	t := time.NewTicker(rl.interval)
	defer t.Stop()
	var pending []string
	var since time.Time
	for {
		select {
		case <-rl.done:
			return
		case <-t.C:
		}
		rl.mu.Lock()
		if len(rl.clients) == 0 {
			rl.running = false
			rl.mu.Unlock()
			return
		}
		rl.mu.Unlock()

		changed := rl.changes()
		if len(changed) > 0 {
			if len(pending) == 0 {
				since = time.Now()
			}
			pending = append(pending, changed...)
			if time.Since(since) < rl.settle {
				continue
			}
		}
		if len(pending) > 0 {
			paths := dedupe(pending)
			rl.broadcast(paths)
			if rl.OnChange != nil {
				rl.OnChange(paths)
			}
			pending = nil
		}
	}
}

func dedupe(paths []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range paths {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

// serve answers ks's own URLs.
func (rl *Reloader) serve(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case reloadScript:
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("X-Robots-Tag", ownPageRobots)
		if r.Method != http.MethodHead {
			fmt.Fprint(w, reloadJS)
		}
	case workerScript:
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
		w.Header().Set("X-Robots-Tag", ownPageRobots)
		if r.Method != http.MethodHead {
			fmt.Fprint(w, workerJS)
		}
	case ReloadEvents:
		rl.events(w, r)
	case pagesReport:
		rl.report(w, r)
	default:
		http.NotFound(w, r)
	}
}

// events streams change notices to a page, as server-sent events.
func (rl *Reloader) events(w http.ResponseWriter, r *http.Request) {
	ch := make(chan []string, 1)
	rl.mu.Lock()
	if rl.stopped {
		rl.mu.Unlock()
		http.Error(w, "503 shutting down", http.StatusServiceUnavailable)
		return
	}
	rl.nextID++
	id := rl.nextID
	rl.clients[id] = &listener{ch: ch, pages: -1}
	if !rl.running {
		rl.running = true
		go rl.loop()
	}
	rl.mu.Unlock()
	rl.pagesChanged()
	defer func() {
		rl.mu.Lock()
		delete(rl.clients, id)
		rl.mu.Unlock()
		rl.pagesChanged()
	}()

	rc := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	fmt.Fprint(w, "retry: 1000\n\n") // reconnect after a second
	fmt.Fprintf(w, "event: ks-stream\ndata: %d\n\n", id)
	rc.Flush()
	keepAlive := time.NewTicker(15 * time.Second)
	defer keepAlive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-rl.done:
			return
		case paths := <-ch:
			b, _ := json.Marshal(paths)
			fmt.Fprintf(w, "data: %s\n\n", b)
		case <-keepAlive.C:
			fmt.Fprint(w, ": keep-alive\n\n")
		}
		if rc.Flush() != nil {
			return
		}
	}
}

// report takes a stream's report of how many pages it carries:
// /__ks/pages?stream=ID&n=PAGES&seq=NUMBER. A report numbered no higher
// than the last is late, and ignored.
func (rl *Reloader) report(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	id, err1 := strconv.Atoi(q.Get("stream"))
	n, err2 := strconv.Atoi(q.Get("n"))
	seq, err3 := strconv.Atoi(q.Get("seq"))
	if err1 != nil || err2 != nil || err3 != nil || n < 0 || n > 10000 {
		http.Error(w, "400 bad report", http.StatusBadRequest)
		return
	}
	rl.mu.Lock()
	l, ok := rl.clients[id]
	changed := ok && seq > l.seq && l.pages != n
	if ok && seq > l.seq {
		l.pages, l.seq = n, seq
	}
	rl.mu.Unlock()
	if changed {
		rl.pagesChanged()
	}
	w.WriteHeader(http.StatusNoContent)
}

// isHTML reports whether name is a page the script should be added to.
func isHTML(name string) bool {
	ext := strings.ToLower(path.Ext(name))
	return ext == ".html" || ext == ".htm"
}

// injectReload adds the script tag to page, before its last </body>, or
// at the end if it has none.
func injectReload(page []byte) []byte {
	// Search the bytes as they are: lower-casing first could change the
	// length of non-ASCII text before it, and the index with it.
	const end = "</body>"
	i := len(page)
	for j := len(page) - len(end); j >= 0; j-- {
		if bytes.EqualFold(page[j:j+len(end)], []byte(end)) {
			i = j
			break
		}
	}
	out := make([]byte, 0, len(page)+len(reloadTag))
	out = append(out, page[:i]...)
	out = append(out, reloadTag...)
	return append(out, page[i:]...)
}
