// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseProxy(t *testing.T) {
	p, err := ParseProxy("/api/=http://localhost:3000")
	if err != nil || p.Prefix != "/api" || p.Target.String() != "http://localhost:3000" {
		t.Fatalf("ParseProxy: %+v, %v", p, err)
	}
	if got := p.String(); got != "/api → http://localhost:3000" {
		t.Errorf("String() = %q", got)
	}
	for _, bad := range []string{
		"/api",                          // no target
		"api=http://localhost:3000",     // no leading /
		"/=http://localhost:3000",       // everything
		"/a/../b=http://localhost:3000", // not plain
		"/__ks=http://localhost:3000",   // ks's own
		"/__ks/x=http://localhost:3000",
		"/api=localhost:3000",       // no scheme
		"/api=ftp://localhost:3000", // not HTTP
		"/api=http://",              // no host
	} {
		if _, err := ParseProxy(bad); err == nil {
			t.Errorf("ParseProxy(%q) accepted it", bad)
		}
	}
}

func TestProxy(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("Cache-Control", "max-age=60")
		fmt.Fprintf(w, "%s %s host=%s body=%s fwd=%s", r.Method, r.URL.RequestURI(), r.Host, body, r.Header.Get("X-Forwarded-Host"))
	}))
	defer backend.Close()
	v1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "v1 %s", r.URL.Path)
	}))
	defer v1.Close()

	dir := t.TempDir()
	s := New(dir, false)
	for _, spec := range []string{"/api=" + backend.URL, "/api/v1=" + v1.URL + "/base"} {
		p, err := ParseProxy(spec)
		if err != nil {
			t.Fatal(err)
		}
		s.Proxies = append(s.Proxies, p)
	}
	send := func(method, target, body string, headers ...string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, target, strings.NewReader(body))
		r.Host = "localhost:8080"
		for i := 0; i+1 < len(headers); i += 2 {
			r.Header.Set(headers[i], headers[i+1])
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	backendHost := strings.TrimPrefix(backend.URL, "http://")

	w := send("POST", "/api/users?x=1", "hi")
	if want := "POST /api/users?x=1 host=" + backendHost + " body=hi fwd=localhost:8080"; w.Code != 200 || body(t, w) != want {
		t.Errorf("POST through the proxy: %d %q, want %q", w.Code, body(t, w), want)
	}
	if cc := w.Header().Values("Cache-Control"); len(cc) != 1 || cc[0] != "max-age=60" {
		t.Errorf("the backend's headers weren't passed on as they are: Cache-Control %q", cc)
	}
	if b := body(t, send("GET", "/api", "")); !strings.HasPrefix(b, "GET /api ") {
		t.Errorf("the prefix itself: %q", b)
	}
	if b := body(t, send("GET", "/api/v1/items", "")); b != "v1 /base/api/v1/items" {
		t.Errorf("the longest prefix should win, with the target's path in front: %q", b)
	}
	if w := send("GET", "/apis", ""); w.Code != 404 {
		t.Errorf("/apis went to the proxy for /api: %d", w.Code)
	}
	if w := send("GET", "/api/../secret", ""); w.Code != 404 || strings.Contains(body(t, w), "host=") {
		t.Errorf("a path that leaves /api once cleaned was proxied: %d %q", w.Code, body(t, w))
	}
	if w := send("POST", "/api/delete", "", "Sec-Fetch-Site", "cross-site", "Sec-Fetch-Mode", "navigate", "Sec-Fetch-Dest", "document"); w.Code != 403 {
		t.Errorf("a form on another site posting through the proxy: %d", w.Code)
	}
	r := httptest.NewRequest("GET", "/api/x", nil)
	r.Host = "attacker.example"
	w = httptest.NewRecorder()
	if s.ServeHTTP(w, r); w.Code != 403 {
		t.Errorf("the host check doesn't cover the proxy: %d", w.Code)
	}

	// The backend is down: a 502 that says so.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	down := "http://" + ln.Addr().String()
	ln.Close()
	p, _ := ParseProxy("/down=" + down)
	s.Proxies = append(s.Proxies, p)
	if w := send("GET", "/down/x", ""); w.Code != 502 || !strings.Contains(body(t, w), "ks couldn't reach "+down+" for /down/x") {
		t.Errorf("backend down: %d %q", w.Code, body(t, w))
	}
}

// A WebSocket (or any upgraded connection) goes through the proxy: ks's
// request logging mustn't stop the connection being taken over.
func TestProxyUpgrade(t *testing.T) {
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Upgrade") != "websocket" {
			http.Error(w, "want an upgrade", 400)
			return
		}
		conn, rw, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		rw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
		rw.Flush()
		line, _ := rw.ReadString('\n')
		rw.WriteString("echo " + line)
		rw.Flush()
	}))
	defer backend.Close()
	s := New(t.TempDir(), false)
	p, err := ParseProxy("/ws=" + backend.URL)
	if err != nil {
		t.Fatal(err)
	}
	s.Proxies = []Proxy{p}
	logged := make(chan int, 1)
	s.OnRequest = func(l RequestLog) { logged <- l.Status }
	ks := httptest.NewServer(s)
	defer ks.Close()

	conn, err := net.Dial("tcp", strings.TrimPrefix(ks.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	fmt.Fprint(conn, "GET /ws/chat HTTP/1.1\r\nHost: localhost\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
	br := bufio.NewReader(conn)
	status, _ := br.ReadString('\n')
	if !strings.Contains(status, "101") {
		t.Fatalf("upgrade through the proxy: %q", status)
	}
	for { // the rest of the headers
		if l, err := br.ReadString('\n'); err != nil || l == "\r\n" {
			break
		}
	}
	fmt.Fprint(conn, "hello\n")
	if got, _ := br.ReadString('\n'); got != "echo hello\n" {
		t.Errorf("over the upgraded connection: %q", got)
	}
	conn.Close()
	if code := <-logged; code != 101 {
		t.Errorf("logged status %d, want 101", code)
	}
}
