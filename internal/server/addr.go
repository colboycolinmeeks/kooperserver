// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"net"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
)

// Listen opens host:port. If tryNext is set and the port can't be used,
// the next ones are tried, up to 20 in all.
func Listen(host string, port int, tryNext bool) (net.Listener, error) {
	const tries = 20
	var firstErr error
	for i := 0; i < tries; i++ {
		ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port+i)))
		if err == nil {
			return ln, nil
		}
		if firstErr == nil {
			firstErr = err
		}
		if !tryNext || port == 0 || port+i >= 65535 {
			break
		}
	}
	return nil, firstErr
}

// BaseURL is the URL of the server listening at addr, without a trailing
// slash. A server listening on every interface is shown as localhost.
func BaseURL(addr net.Addr) string {
	host, port, err := net.SplitHostPort(addr.String())
	if err != nil {
		return "http://" + addr.String()
	}
	if ip := net.ParseIP(host); ip == nil || ip.IsUnspecified() {
		host = "localhost"
	}
	return "http://" + net.JoinHostPort(host, port)
}

// NetworkURL is the URL other machines on the local network can use to
// reach a server listening on every interface at port, from this
// machine's addresses; "" if it has none. Home and office networks use the
// private ranges, so those come first, the commonest first; container and
// VM bridges (often 172.16/12) come last.
func NetworkURL(addrs []net.Addr, port string) string {
	rank := func(ip net.IP) int {
		switch {
		case ip[0] == 192 && ip[1] == 168:
			return 0
		case ip[0] == 10:
			return 1
		case ip.IsPrivate():
			return 2
		}
		return 3 // a public address: unusual, but reachable
	}
	var best net.IP
	for _, a := range addrs {
		n, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		ip := n.IP.To4()
		if ip == nil || !ip.IsGlobalUnicast() { // skips loopback and link-local
			continue
		}
		if best == nil || rank(ip) < rank(best) {
			best = ip
		}
	}
	if best == nil {
		return ""
	}
	return "http://" + net.JoinHostPort(best.String(), port) + "/"
}

// AllInterfaces reports whether host listens on every network interface.
func AllInterfaces(host string) bool {
	ip := net.ParseIP(host)
	return host == "" || (ip != nil && ip.IsUnspecified())
}

// SiteURL is the URL at which the server rooted at root serves p, a path
// inside root. Folders end in '/'.
func SiteURL(base, root, p string, isDir bool) string {
	rel, err := filepath.Rel(root, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return ""
	}
	u := base + "/"
	if rel == "." {
		return u
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	u += strings.Join(parts, "/")
	if isDir {
		u += "/"
	}
	return u
}
