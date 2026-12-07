// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"strings"
)

// Proxy sends the requests under one path to another server, such as an
// API the site talks to: --proxy /api=http://localhost:3000 sends
// /api/users to http://localhost:3000/api/users. The page and its API are
// then on the same origin, so it needs no CORS set up, as with the dev
// servers of Vite or webpack.
//
// The whole path is kept; a path in the target goes in front of it. All
// methods are passed on, and WebSockets too. ks's own checks come first:
// the host name, and requests from other sites. The other server's
// answers are passed on as they are: no live reload, no caching headers.
type Proxy struct {
	Prefix  string   // e.g. /api
	Target  *url.URL // e.g. http://localhost:3000
	handler http.Handler
}

// ParseProxy reads a --proxy value: PATH=URL, e.g. /api=http://localhost:3000.
func ParseProxy(spec string) (Proxy, error) {
	prefix, target, ok := strings.Cut(spec, "=")
	if !ok {
		return Proxy{}, errors.New("give PATH=URL, e.g. /api=http://localhost:3000")
	}
	prefix = strings.TrimSuffix(prefix, "/")
	switch {
	case prefix == "" && strings.HasPrefix(spec, "/"):
		return Proxy{}, errors.New("the path can't be / alone: that would send the whole site to the other server; use a path such as /api")
	case !strings.HasPrefix(prefix, "/"):
		return Proxy{}, errors.New("the path must start with /, e.g. /api")
	case path.Clean(prefix) != prefix:
		return Proxy{}, errors.New("write the path plainly, e.g. /api")
	case strings.HasPrefix(prefix+"/", ReloadPrefix):
		return Proxy{}, fmt.Errorf("%s is ks's own", ReloadPrefix)
	}
	u, err := url.Parse(target)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return Proxy{}, errors.New("the target must be an http:// or https:// URL, e.g. http://localhost:3000")
	}
	p := Proxy{Prefix: prefix, Target: u}
	p.handler = &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(u) // also sends the target's host name, as most servers expect
			pr.SetXForwarded()
		},
		// Never write to the terminal: the UI is drawn there. Failures
		// are answered with a 502 instead, which the request log shows.
		ErrorLog: log.New(io.Discard, "", 0),
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			var reason error = err
			if ue := new(url.Error); errors.As(err, &ue) {
				reason = ue.Err // "connection refused", without the URL again
			}
			http.Error(w, fmt.Sprintf("502 ks couldn't reach %s for %s: %v", u, r.URL.Path, reason), http.StatusBadGateway)
		},
	}
	return p, nil
}

func (p Proxy) String() string { return p.Prefix + " → " + p.Target.String() }

// proxyFor is the proxy for the request path urlPath, or nil. The path is
// matched cleaned, whole parts only (/api, /api/users, but not /apis), and
// the longest prefix wins.
func (s *Server) proxyFor(urlPath string) *Proxy {
	clean := path.Clean("/" + urlPath)
	var best *Proxy
	for i := range s.Proxies {
		p := &s.Proxies[i]
		if (clean == p.Prefix || strings.HasPrefix(clean, p.Prefix+"/")) && (best == nil || len(p.Prefix) > len(best.Prefix)) {
			best = p
		}
	}
	return best
}
