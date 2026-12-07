// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package desktop opens URLs in the browser and copies text to the
// clipboard, with the tools each operating system provides.
package desktop

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// browserEnv overrides how a URL is opened: a command line in which "{url}"
// is replaced by the URL, or to which the URL is added if "{url}" is
// absent, e.g. KS_BROWSER="firefox --new-tab".
const browserEnv = "KS_BROWSER"

// OpenBrowser opens u in the user's browser and returns once the browser
// has been started.
func OpenBrowser(u string) error {
	return startDetached(BrowserCommand(runtime.GOOS, os.Getenv(browserEnv), u))
}

func BrowserCommand(goos, custom, u string) []string {
	if fields := strings.Fields(custom); len(fields) > 0 {
		found := false
		for i, f := range fields {
			if strings.Contains(f, "{url}") {
				fields[i] = strings.ReplaceAll(f, "{url}", u)
				found = true
			}
		}
		if !found {
			fields = append(fields, u)
		}
		return fields
	}
	switch goos {
	case "darwin":
		return []string{"open", u}
	case "windows":
		// Not "cmd /c start": cmd.exe treats '&' in a URL as an operator.
		return []string{"rundll32", "url.dll,FileProtocolHandler", u}
	}
	return []string{"xdg-open", u}
}

// startDetached runs args without waiting for it to finish. Its output is
// discarded so it can't draw over the UI.
func startDetached(args []string) error {
	if len(args) == 0 {
		return errors.New("empty browser command")
	}
	cmd := exec.Command(args[0], args[1:]...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() // reap the child; how it exits doesn't matter
	return nil
}
