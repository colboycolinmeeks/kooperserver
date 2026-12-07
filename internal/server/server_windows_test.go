// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

//go:build windows

package server

import (
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/colboycolinmeeks/kooperserver/internal/testutil"
)

// On a real NTFS volume: other names for a hidden file are refused.
func TestWindowsOtherNamesForHiddenFiles(t *testing.T) {
	dir := t.TempDir()
	testutil.WriteFiles(t, dir, map[string]string{".env": "secret", "page.html": "page", "sub/.env": "secret"})
	s := New(dir, false)
	refused := func(target string) {
		t.Helper()
		if w := get(t, s, "GET", target); w.Code != 404 || strings.Contains(body(t, w), "secret") {
			t.Errorf("GET %s: %d %q", target, w.Code, body(t, w))
		}
	}
	refused("/.env::$DATA")
	refused("/page.html::$DATA")
	refused("/sub%5C.env")
	if w := get(t, s, "GET", "/page.html"); w.Code != 200 {
		t.Errorf("GET /page.html: %d", w.Code)
	}

	long, err := syscall.UTF16PtrFromString(filepath.Join(dir, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]uint16, syscall.MAX_PATH)
	n, err := syscall.GetShortPathName(long, &buf[0], uint32(len(buf)))
	if err != nil || n == 0 || int(n) > len(buf) {
		t.Skip("no short name:", err)
	}
	short := filepath.Base(syscall.UTF16ToString(buf[:n]))
	if short == ".env" {
		t.Skip("this volume doesn't make short names")
	}
	t.Logf("short name of .env: %s", short)
	refused("/" + short)
	refused("/sub/" + short)
}
