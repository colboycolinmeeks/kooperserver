// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Command ks (Kooper Server) serves a folder over HTTP for local web
// development. Its terminal UI browses folders anywhere on disk; the folder
// you choose is served, and choosing a file opens it in the browser.
package main

import (
	"os"

	"github.com/colboycolinmeeks/kooperserver/internal/app"
)

func main() {
	os.Exit(app.Run(os.Args[1:], os.Stdout, os.Stderr))
}
