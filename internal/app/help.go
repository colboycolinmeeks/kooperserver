// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"fmt"
	"io"

	"github.com/colboycolinmeeks/kooperserver/internal/version"
)

// helpText is what --help prints. TestHelpDocumentsEveryFlag checks that
// every flag is in it, so add new flags here too.
const helpText = `%[3]s %[1]s — serve a folder over HTTP for local web development

Usage:
  ks [options] [folder | file]

Arguments:
  folder   serve this folder and open it in the browser
  file     serve the folder the file is in, and open the file
  (none)   browse from the current folder, serving nothing until you
           press s in a folder or enter on a file

A folder's URL serves its index.html, or else its index.htm. A folder with
neither shows a list of its files in the browser to choose from. Like static
hosts, /about serves about.html if nothing is called about, and a path with
no file gets the site's 404.html if it has one. Browsing in ks never
changes what is served; only s, enter on a file, or o does.

Live reload: when a file the page loaded changes, the page reloads, or for
a stylesheet, takes the new one in place. ks adds a small script to HTML
pages for this, and keeps URLs under /__ks/ for itself.

Options (before or after the folder):
  -p, --port N      port to listen on (default %[2]d). If it is taken, the
                    next free port is used, unless you gave --port. 0 picks
                    any free port.
      --host ADDR   address to listen on (default 127.0.0.1, or $KS_HOST).
                    0.0.0.0 shares the site with your network; the
                    title then shows its address there.
      --allow-host NAMES
                    more host names to answer to, comma-separated (or
                    $KS_ALLOW_HOST). ks answers to localhost, *.localhost
                    and IP addresses, and refuses other names so that web
                    pages can't read your files by pointing their own
                    domain at this machine (DNS rebinding). A name starting
                    with '.' allows that domain and everything under it,
                    e.g. .ngrok-free.app; * allows every name.
      --allow-cross-site
                    let pages on other sites load files from ks. Off by
                    default: any site you visit could otherwise load your
                    files into its own page, or find out which exist.
                    Links to ks from other sites, and pages on the same
                    site (localhost:3000 loading from localhost:8080),
                    always work.
  -n, --no-open     don't open the browser
      --no-reload   turn off live reload: pages are sent exactly as they
                    are on disk
      --proxy PATH=URL
                    send requests under PATH to another server, e.g.
                    --proxy /api=http://localhost:3000 sends /api/users to
                    http://localhost:3000/api/users. For a site that talks
                    to an API: it's then on the same origin, so it needs
                    no CORS setup. Give it more than once for more paths.
      --spa         for single-page apps that route in the browser: send
                    the site's index page for any page URL that has no
                    file (requests for other files still get 404)
  -s, --serve       serve without the interactive UI, logging each request
                    to stdout; serves the current folder if none is given
  -a, --all         show and serve hidden files (names starting with '.')
      --follow-links
                    serve through symlinks that lead out of the served
                    folder. Off by default, so a link can't expose files
                    elsewhere on disk; links inside the folder always work.
      --theme NAME  colour theme: blue or bw (default blue, or $KS_THEME)
  -v, --version     print the version, release and build information and exit
  -h, --help        show this help and exit

Keys:
  ↑ ↓  j k  pgup pgdn  g G   move
  → l                        go into the folder under the cursor
  ← h  backspace  u          go up a level
  ~                          go to your home folder
  enter                      open the file in the browser, serving its
                             folder first if it isn't served; or go into
                             the folder
  o                          open what's under the cursor in the browser,
                             serving it first if it isn't served
                             (enter and o ask for a second press when that
                             would replace the folder being served)
  s                          serve the folder you're in (your home
                             folder, a folder above it, or / needs the
                             key pressed twice)
  x                          stop serving
  b                          open the served site's home page
  /                          filter the list by name (enter keeps the
                             filter, esc clears it)
  y                          copy the URL of what's under the cursor
  Y                          copy its address on your network (with
                             --host 0.0.0.0)
  Q                          show that address as a QR code, to open it
                             on your phone (any key closes it)
  L                          show the request log, newest first (f shows
                             only failures; L or esc goes back)
  a                          show or hide hidden files
  r                          refresh
  c                          switch colours
  m                          a menu of every action: the footer shows
                             only those that fit (↑↓ and enter, or an
                             action's key; esc closes it)
  q  ctrl+c                  quit

Environment:
  KS_HOST        default for --host
  KS_ALLOW_HOST  default for --allow-host
  KS_THEME       default for --theme
  KS_BROWSER     command that opens a URL, e.g. "firefox --new-tab"; {url}
                 marks where the URL goes, if not at the end

Examples:
  ks                         browse from here, serve when you're ready
  ks ~/sites/blog            serve a site and open it
  ks ~/sites/blog/about.html serve the site's folder and open about.html
  ks -s --port 3000          serve the current folder on port 3000, no UI
  ks --host 0.0.0.0 -n .     share the current folder on your network

Exit status:
  0  success
  1  the folder can't be served, or the run failed
  2  bad options or arguments
`

func printHelp(w io.Writer) {
	fmt.Fprintf(w, helpText, version.String(), defaultPort, version.AppName)
}
