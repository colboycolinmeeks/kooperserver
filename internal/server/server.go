// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package server is the HTTP side of ks: it serves one folder, which can
// change while it runs, with live reload, a folder listing for folders
// without an index page, and the checks that keep it a local development
// server (host names, hidden files, symlinks).
package server

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/colboycolinmeeks/kooperserver/internal/version"
)

// indexFiles are the pages served for a folder's URL, in order of
// preference. If a folder has neither, ks lists its files instead.
var IndexFiles = []string{"index.html", "index.htm"}

// requestLog describes one request the server answered.
type RequestLog struct {
	When   time.Time
	Method string
	Path   string
	Status int
	Took   time.Duration
}

func (l RequestLog) String() string {
	return fmt.Sprintf("%s %s %s %d %s", l.When.Format("15:04:05"), l.Method,
		l.Path, l.Status, l.Took.Round(100*time.Microsecond))
}

// server serves the files in one folder over HTTP. The folder can be
// changed while it runs.
type Server struct {
	mu         sync.RWMutex
	root       string
	showHidden atomic.Bool
	requests   atomic.Int64

	// onRequest, if set, is called after every request, from the request's
	// goroutine. Set it before the server starts.
	OnRequest func(RequestLog)

	// allowHosts are host names accepted besides localhost, *.localhost
	// and IP addresses; see hostAllowed. Set it before the server starts.
	AllowHosts []string

	// followLinks serves through symlinks that lead out of the folder
	// (--follow-links). Set it before the server starts.
	FollowLinks bool

	// spa serves the top index page for page URLs that don't exist
	// (--spa), for single-page apps that route in the browser. Set it
	// before the server starts.
	SPA bool

	// reload is live reload, or nil if it is off (--no-reload). Set it
	// before the server starts.
	Reload *Reloader
}

func New(root string, showHidden bool) *Server {
	s := &Server{root: root}
	s.showHidden.Store(showHidden)
	return s
}

// Close ends the long-lived live-reload streams, so the HTTP server can
// shut down without waiting for them.
func (s *Server) Close() {
	if s.Reload != nil {
		s.Reload.stop()
	}
}

func (s *Server) Root() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.root
}

// SetRoot serves dir instead ("" for nothing). Open pages reload, so they
// show what is served now.
func (s *Server) SetRoot(dir string) {
	s.mu.Lock()
	changed := s.root != dir
	s.root = dir
	s.mu.Unlock()
	if changed && s.Reload != nil {
		s.Reload.reset()
	}
}

func (s *Server) ShowHidden() bool { return s.showHidden.Load() }

func (s *Server) SetShowHidden(v bool) { s.showHidden.Store(v) }

func (s *Server) Requests() int64 { return s.requests.Load() }

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
	s.serve(rec, r)
	if strings.HasPrefix(r.URL.Path, ReloadPrefix) {
		return // ks's own requests: not the site's, so not counted or logged
	}
	s.requests.Add(1)
	if s.OnRequest != nil {
		s.OnRequest(RequestLog{When: start, Method: r.Method, Path: r.URL.RequestURI(),
			Status: rec.status, Took: time.Since(start)})
	}
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	// A development server: always show the file as it is now. no-cache
	// lets the browser keep a copy but makes it check with ks before each
	// use, so unchanged files come back as a short 304 (see setETag).
	w.Header().Set("Cache-Control", "no-cache")
	// Serve files as the type their extension says, never as a guess: a
	// text file must not be shown as a web page.
	w.Header().Set("X-Content-Type-Options", "nosniff")

	if host := requestHost(r.Host); !s.hostAllowed(host) {
		http.Error(w, fmt.Sprintf("403 blocked: ks doesn't answer to the host name %q. "+
			"It answers to localhost and IP addresses; to allow this name, start ks with --allow-host %s",
			host, host), http.StatusForbidden)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "405 method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if strings.HasPrefix(r.URL.Path, ReloadPrefix) && s.Reload != nil {
		s.Reload.serve(w, r)
		return
	}

	dir := s.Root()
	if dir == "" {
		// Nothing is served until the user picks a folder. With live
		// reload, this page turns into the site as soon as one is served.
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("X-Robots-Tag", ownPageRobots)
		w.WriteHeader(http.StatusServiceUnavailable)
		if r.Method != http.MethodHead {
			idleTemplate.Execute(w, idlePage{Reload: s.reloadTag(), Version: version.Version, Release: version.String()})
		}
		return
	}

	// os.Root keeps every lookup inside the folder, including through
	// symlinks, so a link to /etc can't be followed out of it. With
	// --follow-links, os.DirFS follows them; it still refuses "..".
	var fsys fs.FS = os.DirFS(dir)
	if !s.FollowLinks {
		root, err := os.OpenRoot(dir)
		if err != nil {
			http.Error(w, "500 the folder being served can't be opened", http.StatusInternalServerError)
			return
		}
		defer root.Close()
		fsys = root.FS()
	}

	urlPath := r.URL.Path
	if !strings.HasPrefix(urlPath, "/") {
		urlPath = "/" + urlPath
	}
	name := strings.TrimPrefix(path.Clean(urlPath), "/")
	if name == "" {
		name = "."
	}
	if !s.ShowHidden() && hasHiddenPart(name) {
		http.NotFound(w, r)
		return
	}

	info, err := fs.Stat(fsys, name)
	switch {
	case errors.Is(err, fs.ErrPermission):
		http.Error(w, "403 forbidden", http.StatusForbidden)
		return
	case err != nil:
		// A single-page app routes in the browser: send its page for any
		// page URL it doesn't have a file for.
		if s.SPA && strings.Contains(r.Header.Get("Accept"), "text/html") {
			if idx := FindIndex(fsys, "."); idx != "" {
				if info, err := fs.Stat(fsys, idx); err == nil {
					s.sendFile(w, r, fsys, dir, idx, info)
					return
				}
			}
		}
		http.NotFound(w, r)
		return
	}

	if !info.IsDir() {
		if !info.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		s.sendFile(w, r, fsys, dir, name, info)
		return
	}

	if !strings.HasSuffix(urlPath, "/") {
		// Relative links in the page only work from a URL ending in '/'.
		target := urlPath + "/"
		if r.URL.RawQuery != "" {
			target += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, target, http.StatusMovedPermanently)
		return
	}
	if idx := FindIndex(fsys, name); idx != "" {
		page := path.Join(name, idx)
		if info, err := fs.Stat(fsys, page); err == nil {
			s.sendFile(w, r, fsys, dir, page, info)
			return
		}
	}
	if s.Reload != nil {
		// A listing changes when files are added or removed, which
		// changes the folder's own modification time.
		s.Reload.track(filepath.Join(dir, filepath.FromSlash(name)), urlPath)
	}
	s.list(w, r, fsys, name, urlPath)
}

// sendFile sends the file name of fsys, a regular file whose details are
// info, from the served folder dir. With live reload, it is remembered so
// that changes reach the page, and HTML pages get the reload script.
func (s *Server) sendFile(w http.ResponseWriter, r *http.Request, fsys fs.FS, dir, name string, info fs.FileInfo) {
	if s.Reload == nil {
		setETag(w, info, "")
		http.ServeFileFS(w, r, fsys, name)
		return
	}
	s.Reload.track(filepath.Join(dir, filepath.FromSlash(name)), r.URL.Path)
	if !isHTML(name) {
		setETag(w, info, "")
		http.ServeFileFS(w, r, fsys, name)
		return
	}
	page, err := fs.ReadFile(fsys, name)
	if err != nil {
		http.Error(w, "500 the file can't be read", http.StatusInternalServerError)
		return
	}
	// The tag differs from the file's own, so a copy cached without the
	// script (from a run with --no-reload) isn't reused, or the reverse.
	setETag(w, info, "r")
	http.ServeContent(w, r, name, info.ModTime(), bytes.NewReader(injectReload(page)))
}

// reloadTag is the script tag for ks's own pages: empty without live
// reload.
func (s *Server) reloadTag() template.HTML {
	if s.Reload == nil {
		return ""
	}
	return reloadTag
}

// ownPageRobots keeps ks's own pages (folder listings and "nothing
// served") out of search engines, should ks be reached through a tunnel.
// They list file names, not content anyone means to publish; nofollow
// stops a crawler walking from one listing to the next. The site's own
// files are sent as they are, so a site's SEO is its own.
const ownPageRobots = "noindex, nofollow"

// setETag tags the response with the file's exact version, which
// ServeContent then checks against the browser's If-None-Match before
// If-Modified-Since. Last-Modified only counts whole seconds: without the
// tag, a file saved twice within a second would wrongly come back as 304
// Not Modified, and the browser would keep showing the first save.
func setETag(w http.ResponseWriter, info fs.FileInfo, variant string) {
	w.Header().Set("ETag", fmt.Sprintf(`"%x-%x%s"`, info.ModTime().UnixNano(), info.Size(), variant))
}

// requestHost is the host name in a Host header: lower case, without the
// port, IPv6 brackets or a trailing dot.
func requestHost(hostHeader string) string {
	host := hostHeader
	if h, _, err := net.SplitHostPort(hostHeader); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.Trim(host, "[]"), ".")
	return strings.ToLower(host)
}

// hostAllowed reports whether to answer a request for host.
//
// This blocks DNS rebinding: a web page on another site points its own
// domain at this machine and reads whatever ks serves, as the browser sees
// that as the page's own site. Such a request always carries the
// attacker's domain name, never localhost or a bare IP address, so those
// are allowed, along with any names the user allowed with --allow-host. A
// name starting with '.' allows that domain and everything under it; "*"
// allows every name.
func (s *Server) hostAllowed(host string) bool {
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") ||
		net.ParseIP(host) != nil {
		return true // an empty Host can't come from a browser
	}
	for _, a := range s.AllowHosts {
		a = strings.ToLower(strings.TrimSuffix(a, "."))
		switch {
		case a == "*", a == host:
			return true
		case strings.HasPrefix(a, ".") && (host == a[1:] || strings.HasSuffix(host, a)):
			return true
		}
	}
	return false
}

// hasHiddenPart reports whether any element of the slash-separated path
// name starts with '.', apart from .well-known.
func hasHiddenPart(name string) bool {
	for _, part := range strings.Split(name, "/") {
		if IsHidden(part) {
			return true
		}
	}
	return false
}

func IsHidden(name string) bool {
	return strings.HasPrefix(name, ".") && name != "." && name != ".." && name != ".well-known"
}

// findIndex returns the name of the index page in the folder dir of fsys,
// or "" if it has none.
func FindIndex(fsys fs.FS, dir string) string {
	for _, n := range IndexFiles {
		if info, err := fs.Stat(fsys, path.Join(dir, n)); err == nil && info.Mode().IsRegular() {
			return n
		}
	}
	return ""
}

// statusRecorder notes the status code written, for the request log.
type statusRecorder struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (r *statusRecorder) WriteHeader(code int) {
	if !r.wrote {
		r.status, r.wrote = code, true
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	r.wrote = true
	return r.ResponseWriter.Write(b)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
