// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/colboycolinmeeks/kooperserver/internal/testutil"
	"github.com/colboycolinmeeks/kooperserver/internal/version"
)

// get sends a request as a browser on this machine would, to localhost.
func get(t *testing.T, h http.Handler, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	return getHost(t, h, method, target, "localhost:8080")
}

func getHost(t *testing.T, h http.Handler, method, target, host string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, target, nil)
	r.Host = host
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func body(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	b, err := io.ReadAll(w.Result().Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestServeIndexPages(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteFiles(t, dir, map[string]string{
		"index.html":          "root html",
		"index.htm":           "root htm",
		"old/index.htm":       "old htm",
		"none/page.html":      "a page",
		"none/sub/":           "",
		"css/site.css":        "body{}",
		"with space/a b.html": "spaced",
	})
	s := New(dir, false)

	cases := []struct {
		target string
		status int
		want   string
	}{
		{"/", 200, "root html"}, // index.html beats index.htm
		{"/old/", 200, "old htm"},
		{"/none/page.html", 200, "a page"},
		{"/css/site.css", 200, "body{}"},
		{"/with%20space/a%20b.html", 200, "spaced"},
		{"/missing.html", 404, ""},
		{"/../../etc/passwd", 404, ""},
	}
	for _, c := range cases {
		w := get(t, s, "GET", c.target)
		if w.Code != c.status {
			t.Errorf("GET %s: status %d, want %d", c.target, w.Code, c.status)
			continue
		}
		if c.want != "" && body(t, w) != c.want {
			t.Errorf("GET %s: body %q, want %q", c.target, body(t, w), c.want)
		}
	}

	// A folder without a trailing slash redirects, keeping the query.
	w := get(t, s, "GET", "/old?x=1")
	if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != "/old/?x=1" {
		t.Errorf("GET /old?x=1: %d to %q, want 301 to /old/?x=1", w.Code, w.Header().Get("Location"))
	}
	if got := w.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("Cache-Control = %q, want no-cache", got)
	}
}

func TestListingWhenNoIndex(t *testing.T) {
	// A name the page must escape, and one that looks like a URL scheme.
	// Windows allows neither < > nor : in file names.
	odd, oddEscaped, scheme := "<b>odd&name.html", "&lt;b&gt;odd&amp;name.html", "a:b.html"
	if runtime.GOOS == "windows" {
		odd, oddEscaped, scheme = "odd&name'.html", "odd&amp;name&#39;.html", ""
	}
	dir := t.TempDir()
	files := map[string]string{
		"page.html":         "x",
		"sub/":              "",
		odd:                 "x",
		".secret":           "x",
		"z/inner/deep.html": "x",
	}
	if scheme != "" {
		files[scheme] = "x"
	}
	testutil.WriteFiles(t, dir, files)
	s := New(dir, false)
	w := get(t, s, "GET", "/")
	if w.Code != 200 {
		t.Fatalf("status %d", w.Code)
	}
	b := body(t, w)
	wants := []string{`href="./page.html"`, `href="./sub/"`, `>sub/</a>`, oddEscaped}
	if scheme != "" {
		wants = append(wants, `href="./`+scheme+`"`)
	}
	for _, want := range wants {
		if !strings.Contains(b, want) {
			t.Errorf("listing lacks %s", want)
		}
	}
	if strings.Contains(b, ">"+odd+"<") {
		t.Error("listing doesn't escape file names")
	}
	if strings.Contains(b, ".secret") {
		t.Error("listing shows a hidden file")
	}
	if strings.Contains(b, `href="../"`) {
		t.Error("the top folder links to its parent")
	}
	if b := body(t, get(t, s, "GET", "/z/inner/")); !strings.Contains(b, `href="../"`) {
		t.Error("a subfolder listing doesn't link to its parent")
	}
}

func TestHiddenFiles(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteFiles(t, dir, map[string]string{
		".env":                   "SECRET=1",
		".git/config":            "x",
		".well-known/security":   "contact",
		"public/.hidden/x.html":  "x",
		"public/visible.html":    "x",
		"public/.hidden/ok.html": "x",
	})
	s := New(dir, false)
	for _, p := range []string{"/.env", "/.git/config", "/public/.hidden/x.html", "/.git/"} {
		if w := get(t, s, "GET", p); w.Code != 404 {
			t.Errorf("GET %s: status %d, want 404 while hidden files are off", p, w.Code)
		}
	}
	if w := get(t, s, "GET", "/.well-known/security"); w.Code != 200 {
		t.Errorf(".well-known: status %d, want 200", w.Code)
	}
	s.SetShowHidden(true)
	if w := get(t, s, "GET", "/.env"); w.Code != 200 {
		t.Errorf("GET /.env with hidden files on: status %d, want 200", w.Code)
	}
}

func TestSymlinkCannotEscape(t *testing.T) {
	outside := t.TempDir()
	testutil.WriteFiles(t, outside, map[string]string{"secret.txt": "secret"})
	dir := t.TempDir()
	testutil.WriteFiles(t, dir, map[string]string{"real.txt": "real"})
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(dir, "link.txt")); err != nil {
		t.Skip("symlinks not supported:", err)
	}
	if err := os.Symlink("real.txt", filepath.Join(dir, "inside.txt")); err != nil {
		t.Fatal(err)
	}
	s := New(dir, false)
	if w := get(t, s, "GET", "/link.txt"); w.Code == 200 {
		t.Errorf("a symlink out of the folder was served: %q", body(t, w))
	}
	if w := get(t, s, "GET", "/inside.txt"); w.Code != 200 || body(t, w) != "real" {
		t.Errorf("a symlink inside the folder: status %d", w.Code)
	}
}

func TestMethodsAndLogging(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteFiles(t, dir, map[string]string{"a.txt": "hello"})
	s := New(dir, false)
	var logs []RequestLog
	s.OnRequest = func(l RequestLog) { logs = append(logs, l) }

	if w := get(t, s, "POST", "/a.txt"); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: status %d, want 405", w.Code)
	}
	if w := get(t, s, "HEAD", "/a.txt"); w.Code != 200 || w.Body.Len() != 0 {
		t.Errorf("HEAD: status %d, %d bytes", w.Code, w.Body.Len())
	}
	get(t, s, "GET", "/nope?q=1")
	if s.Requests() != 3 || len(logs) != 3 {
		t.Fatalf("counted %d requests, logged %d; want 3", s.Requests(), len(logs))
	}
	if l := logs[2]; l.Method != "GET" || l.Path != "/nope?q=1" || l.Status != 404 {
		t.Errorf("log = %+v", l)
	}
}

func TestSetRoot(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	testutil.WriteFiles(t, a, map[string]string{"index.html": "A"})
	testutil.WriteFiles(t, b, map[string]string{"index.htm": "B"})
	s := New(a, false)
	if got := body(t, get(t, s, "GET", "/")); got != "A" {
		t.Fatalf("got %q", got)
	}
	s.SetRoot(b)
	if got := body(t, get(t, s, "GET", "/")); got != "B" {
		t.Errorf("after SetRoot got %q, want B", got)
	}
}

func TestSiteURL(t *testing.T) {
	root := filepath.FromSlash("/srv/site")
	j := func(p string) string { return filepath.Join(root, filepath.FromSlash(p)) }
	cases := []struct {
		p     string
		isDir bool
		want  string
	}{
		{root, true, "http://h:1/"},
		{j("index.html"), false, "http://h:1/index.html"},
		{j("a b/c#d?.html"), false, "http://h:1/a%20b/c%23d%3F.html"},
		{j("docs"), true, "http://h:1/docs/"},
		{j("café/ü.html"), false, "http://h:1/caf%C3%A9/%C3%BC.html"},
		{filepath.FromSlash("/srv/other"), true, ""},
	}
	for _, c := range cases {
		if got := SiteURL("http://h:1", root, c.p, c.isDir); got != c.want {
			t.Errorf("siteURL(%q) = %q, want %q", c.p, got, c.want)
		}
	}
}

func TestListenTriesNextPort(t *testing.T) {
	first, err := Listen("127.0.0.1", 0, false)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	n := first.Addr().(*net.TCPAddr).Port
	if _, err := Listen("127.0.0.1", n, false); err == nil {
		t.Error("listen on a taken port without tryNext succeeded")
	}
	ln, err := Listen("127.0.0.1", n, true)
	if err != nil {
		t.Fatalf("tryNext: %v", err)
	}
	defer ln.Close()
	if ln.Addr().String() == first.Addr().String() {
		t.Error("got the taken port")
	}
}

func TestHumanSize(t *testing.T) {
	for n, want := range map[int64]string{0: "0 B", 1023: "1023 B", 1024: "1.0 KB", 1536: "1.5 KB", 5 << 20: "5.0 MB"} {
		if got := HumanSize(n); got != want {
			t.Errorf("humanSize(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestNothingServedUntilAsked(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteFiles(t, dir, map[string]string{"index.html": "home"})
	s := New("", false)
	for _, p := range []string{"/", "/index.html", "/../etc/passwd"} {
		w := get(t, s, "GET", p)
		if w.Code != http.StatusServiceUnavailable || !strings.Contains(body(t, w), "Nothing is being served") {
			t.Errorf("GET %s with nothing served: status %d", p, w.Code)
		}
	}
	if b := body(t, get(t, s, "GET", "/")); !strings.Contains(b, "Kooper Server "+version.Version) || !strings.Contains(b, "what's new") {
		t.Errorf("the nothing-served page lacks the version and what's new:\n%s", b)
	}
	s.SetRoot(dir)
	if got := body(t, get(t, s, "GET", "/")); got != "home" {
		t.Errorf("after SetRoot got %q", got)
	}
}

func TestHostCheckBlocksDNSRebinding(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteFiles(t, dir, map[string]string{"notes.txt": "private"})
	s := New(dir, false)
	s.AllowHosts = []string{"my.box", ".ngrok-free.app"}
	cases := []struct {
		host string
		ok   bool
	}{
		{"localhost:8080", true},
		{"LOCALHOST", true},
		{"localhost.:8080", true},
		{"app.localhost:8080", true},
		{"127.0.0.1:8080", true},
		{"[::1]:8080", true},
		{"192.168.1.20:8080", true}, // someone on the network, by IP
		{"", true},
		{"my.box:8080", true},
		{"abc.ngrok-free.app", true},
		{"ngrok-free.app", true},
		{"attacker.example:8080", false}, // the rebinding attack
		{"attacker.example.", false},
		{"localhost.attacker.example", false},
		{"evilngrok-free.app", false},
		{"my.box.attacker.example", false},
	}
	for _, c := range cases {
		w := getHost(t, s, "GET", "/notes.txt", c.host)
		if got := w.Code == 200; got != c.ok {
			t.Errorf("Host %q: status %d, want allowed=%v", c.host, w.Code, c.ok)
		}
		if !c.ok && strings.Contains(body(t, w), "private") {
			t.Errorf("Host %q: the file leaked", c.host)
		}
	}
	// Nothing served yet: still blocked, not the idle page.
	s.SetRoot("")
	if w := getHost(t, s, "GET", "/", "attacker.example"); w.Code != http.StatusForbidden {
		t.Errorf("idle server answered a blocked host with %d", w.Code)
	}
	s.AllowHosts = []string{"*"}
	s.SetRoot(dir)
	if w := getHost(t, s, "GET", "/notes.txt", "anything.example"); w.Code != 200 {
		t.Errorf("--allow-host '*' still blocked: %d", w.Code)
	}
}

func TestNoSniff(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteFiles(t, dir, map[string]string{"README": "<script>alert(1)</script>"})
	s := New(dir, false)
	for _, p := range []string{"/README", "/", "/missing"} {
		if got := get(t, s, "GET", p).Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("GET %s: X-Content-Type-Options = %q", p, got)
		}
	}
}

// Unchanged files come back as 304, and a file saved twice within the same
// second is still seen as changed.
func TestRevalidation(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteFiles(t, dir, map[string]string{"app.js": "one", "site/index.html": "home"})
	s := New(dir, false)
	p := filepath.Join(dir, "app.js")
	sec := time.Now().Truncate(time.Second).Add(-time.Hour)
	if err := os.Chtimes(p, sec, sec.Add(100*time.Millisecond)); err != nil {
		t.Fatal(err)
	}

	cond := func(target, etag string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", target, nil)
		r.Host = "localhost"
		r.Header.Set("If-None-Match", etag)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}

	first := get(t, s, "GET", "/app.js")
	tag := first.Header().Get("ETag")
	if tag == "" || first.Header().Get("Last-Modified") == "" {
		t.Fatalf("no validators: ETag %q", tag)
	}
	if w := cond("/app.js", tag); w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Errorf("unchanged file: status %d, %d bytes; want an empty 304", w.Code, w.Body.Len())
	}

	// Same size, same second, new content.
	if err := os.WriteFile(p, []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, sec, sec.Add(600*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if w := cond("/app.js", tag); w.Code != 200 || body(t, w) != "two" {
		t.Errorf("file saved again within the second: status %d, body %q; want the new file", w.Code, body(t, w))
	}

	// A folder's index page is tagged too.
	page := get(t, s, "GET", "/site/")
	if w := cond("/site/", page.Header().Get("ETag")); page.Header().Get("ETag") == "" || w.Code != http.StatusNotModified {
		t.Errorf("index page: ETag %q, revalidation status %d", page.Header().Get("ETag"), w.Code)
	}
}

func TestFollowLinks(t *testing.T) {
	outside := t.TempDir()
	testutil.WriteFiles(t, outside, map[string]string{"shared/logo.svg": "<svg/>"})
	dir := t.TempDir()
	testutil.WriteFiles(t, dir, map[string]string{"page.html": "x"})
	if err := os.Symlink(filepath.Join(outside, "shared"), filepath.Join(dir, "assets")); err != nil {
		t.Skip("symlinks not supported:", err)
	}
	s := New(dir, false)
	if w := get(t, s, "GET", "/assets/logo.svg"); w.Code != 404 {
		t.Errorf("link out of the folder served by default: %d", w.Code)
	}
	if b := body(t, get(t, s, "GET", "/")); strings.Contains(b, "assets") {
		t.Error("the listing shows a link the server won't follow")
	}

	s.FollowLinks = true
	if w := get(t, s, "GET", "/assets/logo.svg"); w.Code != 200 || body(t, w) != "<svg/>" {
		t.Errorf("--follow-links: status %d", w.Code)
	}
	if b := body(t, get(t, s, "GET", "/")); !strings.Contains(b, `href="./assets/"`) {
		t.Error("--follow-links: the listing doesn't show the linked folder")
	}
	if w := get(t, s, "GET", "/../../etc/passwd"); w.Code != 404 {
		t.Errorf("--follow-links: path traversal answered %d", w.Code)
	}
}

// BehindLink is how the UI knows what the server will serve, so it must
// agree with the server's answers, with and without --follow-links.
func TestBehindLink(t *testing.T) {
	outside := t.TempDir()
	testutil.WriteFiles(t, outside, map[string]string{"shared/a.css": ""})
	dir := t.TempDir()
	testutil.WriteFiles(t, dir, map[string]string{"css/site.css": ""})
	if err := os.Symlink(filepath.Join(outside, "shared"), filepath.Join(dir, "assets")); err != nil {
		t.Skip("symlinks not supported:", err)
	}
	if err := os.Symlink("css", filepath.Join(dir, "styles")); err != nil {
		t.Fatal(err)
	}
	s := New(dir, false)
	cases := []struct {
		rel, url string
		behind   bool
	}{
		{"css/site.css", "/css/site.css", false},
		{"styles/site.css", "/styles/site.css", false}, // a link that stays inside
		{"assets", "/assets/", true},
		{"assets/a.css", "/assets/a.css", true},
		{"missing", "", false}, // not a question of links
		{".", "/", false},
	}
	for _, follow := range []bool{false, true} {
		s.FollowLinks = follow
		for _, c := range cases {
			want := c.behind && !follow
			if got := s.BehindLink(dir, filepath.Join(dir, c.rel)); got != want {
				t.Errorf("follow %v: BehindLink(%q) = %v, want %v", follow, c.rel, got, want)
			}
			if c.url == "" {
				continue
			}
			if code := get(t, s, "GET", c.url).Code; (code == 404) != want {
				t.Errorf("follow %v: BehindLink(%q) = %v, but the server answered %d", follow, c.rel, want, code)
			}
		}
	}
	if s.BehindLink("", filepath.Join(dir, "assets")) || s.BehindLink(dir, outside) {
		t.Error("BehindLink outside the served folder, or with nothing served")
	}
}

func TestNetworkURL(t *testing.T) {
	ipnet := func(s string) net.Addr {
		ip, n, err := net.ParseCIDR(s)
		if err != nil {
			t.Fatal(err)
		}
		n.IP = ip
		return n
	}
	cases := []struct {
		addrs []string
		want  string
	}{
		{[]string{"127.0.0.1/8", "::1/128"}, ""},
		{[]string{"127.0.0.1/8", "169.254.3.4/16", "fe80::1/64"}, ""},
		{[]string{"127.0.0.1/8", "172.17.0.1/16", "192.168.1.20/24"}, "http://192.168.1.20:8080/"},
		{[]string{"172.17.0.1/16", "10.0.0.5/8"}, "http://10.0.0.5:8080/"},
		{[]string{"172.17.0.1/16"}, "http://172.17.0.1:8080/"},
		{[]string{"2001:db8::1/64", "203.0.113.9/24"}, "http://203.0.113.9:8080/"},
	}
	for _, c := range cases {
		var addrs []net.Addr
		for _, a := range c.addrs {
			addrs = append(addrs, ipnet(a))
		}
		if got := NetworkURL(addrs, "8080"); got != c.want {
			t.Errorf("networkURL(%v) = %q, want %q", c.addrs, got, c.want)
		}
	}
}

// ks's own pages stay out of search engines; the site's own files are
// sent untouched.
func TestRobots(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteFiles(t, dir, map[string]string{"index.html": "<body>home</body>", "docs/a.txt": "a"})
	s := New(dir, false)
	s.Reload = NewReloader()
	defer s.Close()
	check := func(what, target string, own bool) {
		t.Helper()
		w := get(t, s, "GET", target)
		hdr := w.Header().Get("X-Robots-Tag")
		meta := strings.Contains(body(t, w), `<meta name="robots" content="noindex, nofollow">`)
		if own && (hdr != "noindex, nofollow" || !meta) {
			t.Errorf("%s: X-Robots-Tag %q, meta tag %v", what, hdr, meta)
		}
		if !own && (hdr != "" || meta) {
			t.Errorf("%s: the site's own file was marked noindex", what)
		}
	}
	check("listing", "/docs/", true)
	check("index page", "/", false)
	check("file", "/docs/a.txt", false)
	if h := get(t, s, "GET", reloadScript).Header().Get("X-Robots-Tag"); h == "" {
		t.Error("the reload script has no X-Robots-Tag")
	}
	s.SetRoot("")
	check("nothing served", "/", true)
	for _, m := range []string{"GET", "HEAD"} {
		if h := get(t, s, m, "/").Header().Get("X-Robots-Tag"); h == "" {
			t.Errorf("%s of the nothing-served page has no X-Robots-Tag", m)
		}
	}
}

func TestCrossSite(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteFiles(t, dir, map[string]string{"index.html": "home", "secret.js": "let key = 1"})
	s := New(dir, false)
	s.Reload = NewReloader()
	defer s.Close()
	req := func(target, site, mode, dest string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", target, nil)
		r.Host = "localhost:8080"
		for k, v := range map[string]string{"Sec-Fetch-Site": site, "Sec-Fetch-Mode": mode, "Sec-Fetch-Dest": dest} {
			if v != "" {
				r.Header.Set(k, v)
			}
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	cases := []struct {
		what, target, site, mode, dest string
		want                           int
	}{
		{"curl, no Sec-Fetch headers", "/secret.js", "", "", "", 200},
		{"typed in the address bar", "/", "none", "navigate", "document", 200},
		{"the page's own script", "/secret.js", "same-origin", "no-cors", "script", 200},
		{"localhost:3000 loading from localhost:8080", "/secret.js", "same-site", "no-cors", "script", 200},
		{"a link from another site", "/", "cross-site", "navigate", "document", 200},
		{"another site's <script>", "/secret.js", "cross-site", "no-cors", "script", 403},
		{"another site's <img> probe", "/secret.js", "cross-site", "no-cors", "image", 403},
		{"another site's frame", "/", "cross-site", "navigate", "iframe", 403},
		{"another site's fetch", "/secret.js", "cross-site", "cors", "empty", 403},
		{"another site and ks's own URLs", reloadScript, "cross-site", "no-cors", "script", 403},
	}
	for _, c := range cases {
		w := req(c.target, c.site, c.mode, c.dest)
		if w.Code != c.want {
			t.Errorf("%s: %d, want %d", c.what, w.Code, c.want)
		}
		if c.want == 403 && strings.Contains(body(t, w), "let key") {
			t.Errorf("%s: the file was sent", c.what)
		}
		if got := w.Header().Get("Cross-Origin-Resource-Policy"); got != "same-site" {
			t.Errorf("%s: Cross-Origin-Resource-Policy %q", c.what, got)
		}
	}

	s.AllowCrossSite = true
	w := req("/secret.js", "cross-site", "no-cors", "script")
	if w.Code != 200 || w.Header().Get("Cross-Origin-Resource-Policy") != "" {
		t.Errorf("--allow-cross-site: %d, Cross-Origin-Resource-Policy %q", w.Code, w.Header().Get("Cross-Origin-Resource-Policy"))
	}
}

func TestWindowsAlias(t *testing.T) {
	fsys := fstest.MapFS{
		".env":         {Data: []byte("secret")},
		"page.html":    {Data: []byte("x")},
		"report~1.txt": {Data: []byte("a real name with ~")},
		"sub/a~b.css":  {Data: []byte("x")},
		"sub/.git/x":   {Data: []byte("x")},
	}
	for name, want := range map[string]bool{
		"page.html":        false,
		"report~1.txt":     false,
		"REPORT~1.TXT":     false, // the same name: Windows ignores case
		"sub/a~b.css":      false,
		"ENV~1":            true, // a short name for .env
		"sub/A~1.CSS":      true,
		"missing~1/x":      true,
		".env::$DATA":      true,
		"page.html::$DATA": true,
		"c:":               true,
		`sub\.git\x`:       true,
		`sub\a~b.css`:      true,
	} {
		if got := windowsAlias("windows", fsys, name); got != want {
			t.Errorf("windows: windowsAlias(%q) = %v, want %v", name, got, want)
		}
		if windowsAlias("linux", fsys, name) {
			t.Errorf("linux: windowsAlias(%q) = true; ~, : and \\ are ordinary there", name)
		}
	}
}

func TestNotFoundPage(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteFiles(t, dir, map[string]string{"index.html": "home", ".env": "secret"})
	s := New(dir, false)
	if w := get(t, s, "GET", "/missing"); w.Code != 404 || !strings.Contains(body(t, w), "404 page not found") {
		t.Errorf("without a 404.html: %d %q", w.Code, body(t, w))
	}

	testutil.WriteFiles(t, dir, map[string]string{"404.html": "<body>lost</body>"})
	for _, target := range []string{"/missing", "/deep/missing.js", "/.env"} {
		w := get(t, s, "GET", target)
		if w.Code != 404 || body(t, w) != "<body>lost</body>" || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
			t.Errorf("%s: %d %q", target, w.Code, body(t, w))
		}
	}
	if w := get(t, s, "HEAD", "/missing"); w.Code != 404 || w.Body.Len() != 0 {
		t.Errorf("HEAD: %d with %d bytes", w.Code, w.Body.Len())
	}

	// With live reload: the script, and the page reloads when 404.html
	// changes, or when the missing file appears.
	s.Reload = NewReloader()
	defer s.Close()
	if b := body(t, get(t, s, "GET", "/missing")); b != "<body>lost"+reloadTag+"</body>" {
		t.Errorf("404.html with live reload: %q", b)
	}
	if len(s.Reload.urls[filepath.Join(dir, "404.html")]) == 0 || len(s.Reload.urls[filepath.Join(dir, "missing")]) == 0 {
		t.Error("neither 404.html nor the missing file is watched")
	}
	get(t, s, "GET", "/.env")
	if _, ok := s.Reload.urls[filepath.Join(dir, ".env")]; ok {
		t.Error("a hidden file was watched")
	}
}

func TestCleanURLs(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteFiles(t, dir, map[string]string{
		"about.html": "about", "blog/post.html": "post", "docs.html": "docs page", "docs/index.html": "docs folder",
		".secret.html": "secret",
	})
	s := New(dir, false)
	for target, want := range map[string]string{
		"/about":      "about",
		"/about.html": "about",
		"/blog/post":  "post",
	} {
		if w := get(t, s, "GET", target); w.Code != 200 || body(t, w) != want {
			t.Errorf("%s: %d %q, want %q", target, w.Code, body(t, w), want)
		}
	}
	if w := get(t, s, "GET", "/about/"); w.Code != 404 {
		t.Errorf("/about/ (where relative links would break): %d", w.Code)
	}
	if w := get(t, s, "GET", "/docs"); w.Code != 301 {
		t.Errorf("/docs: a folder wins over docs.html, as before: %d", w.Code)
	}
	if w := get(t, s, "GET", "/.secret"); w.Code != 404 {
		t.Errorf("a clean URL for a hidden page: %d", w.Code)
	}
}
