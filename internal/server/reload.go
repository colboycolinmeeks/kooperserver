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
	"strings"
	"sync"
	"time"
)

// reloadPrefix starts the URLs ks keeps for itself.
const ReloadPrefix = "/__ks/"

const (
	ReloadEvents = ReloadPrefix + "events"    // the event stream pages listen to
	reloadScript = ReloadPrefix + "reload.js" // the script added to pages
	reloadTag    = `<script src="` + reloadScript + `"></script>`
)

// The script added to HTML pages. A change that is only stylesheets is
// swapped in place, keeping the page's scroll position and state; anything
// else reloads the page. EventSource reconnects by itself if ks restarts.
const reloadJS = `(() => {
  if (window.__ks) return;
  window.__ks = true;
  const events = new EventSource("` + ReloadEvents + `");
  events.onmessage = (e) => {
    const paths = JSON.parse(e.data);
    if (paths.length && paths.every((p) => /\.css$/i.test(p))) {
      let swapped = false;
      for (const link of document.querySelectorAll('link[rel~="stylesheet"][href]')) {
        const url = new URL(link.href, location.href);
        if (url.origin === location.origin && paths.includes(decodeURIComponent(url.pathname))) {
          url.searchParams.set("ks", Date.now());
          link.href = url.href;
          swapped = true;
        }
      }
      if (swapped) return;
    }
    location.reload();
  };
})();
`

// maxWatched caps how many files are checked; past it, the oldest is
// dropped. A page that loads more than this is unusual.
const maxWatched = 1000

type Reloader struct {
	interval time.Duration // how often files are checked
	settle   time.Duration // the longest a burst of changes is held back

	mu      sync.Mutex
	files   map[string]watched // by absolute path
	order   []string           // paths in the order they were added
	clients map[chan []string]struct{}
	running bool // the checking loop is running
	done    chan struct{}
	stopped bool
}

// watched is what a file was like when it was sent.
type watched struct {
	url    string // the URL path it was sent for
	mod    time.Time
	size   int64
	exists bool
}

func NewReloader() *Reloader {
	return &Reloader{
		interval: 250 * time.Millisecond,
		settle:   time.Second,
		files:    map[string]watched{},
		clients:  map[chan []string]struct{}{},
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

// track remembers the file at abs, sent for urlPath, as it is now.
func (rl *Reloader) track(abs, urlPath string) {
	w := stat(abs)
	w.url = urlPath
	rl.mu.Lock()
	defer rl.mu.Unlock()
	if _, ok := rl.files[abs]; !ok {
		if len(rl.order) >= maxWatched {
			delete(rl.files, rl.order[0])
			rl.order = rl.order[1:]
		}
		rl.order = append(rl.order, abs)
	}
	rl.files[abs] = w
}

// reset forgets every file and tells every page to reload: the folder
// being served has changed.
func (rl *Reloader) reset() {
	rl.mu.Lock()
	rl.files, rl.order = map[string]watched{}, nil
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

func (rl *Reloader) broadcast(paths []string) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	for ch := range rl.clients {
		select {
		case ch <- paths:
		default: // that page already has a reload waiting
		}
	}
}

// changes checks every file and returns the URL paths of those that
// changed since they were sent or last checked.
func (rl *Reloader) changes() []string {
	type item struct {
		abs string
		was watched
	}
	rl.mu.Lock()
	items := make([]item, 0, len(rl.files))
	for abs, w := range rl.files {
		items = append(items, item{abs, w})
	}
	rl.mu.Unlock()

	var changed []string
	now := map[string]watched{}
	for _, it := range items { // stat without holding the lock
		w := stat(it.abs)
		w.url = it.was.url
		if w != it.was {
			changed = append(changed, w.url)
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
			rl.broadcast(dedupe(pending))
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
	case ReloadEvents:
		rl.events(w, r)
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
	rl.clients[ch] = struct{}{}
	if !rl.running {
		rl.running = true
		go rl.loop()
	}
	rl.mu.Unlock()
	defer func() {
		rl.mu.Lock()
		delete(rl.clients, ch)
		rl.mu.Unlock()
	}()

	rc := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	fmt.Fprint(w, "retry: 1000\n\n") // reconnect after a second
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
