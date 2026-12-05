# Kooper Server

[![CI](https://github.com/colboycolinmeeks/kooperserver/actions/workflows/ci.yml/badge.svg)](https://github.com/colboycolinmeeks/kooperserver/actions/workflows/ci.yml)
[![Release](https://img.shields.io/badge/release-v1.0.0-blue)](https://github.com/colboycolinmeeks/kooperserver/releases/latest)
[![License: Apache 2.0](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)

**ks** is a small HTTP server for local web development, with a terminal UI.
Browse anywhere on disk, serve the folder you want, and open files from it
in your browser. Pages reload by themselves when you save.

```
 ks 1.0.0  http://127.0.0.1:8080/   serving ~/sites/blog · default page index.html · 3 requests
 ~/sites/blog/ ● served
  NAME                                              SIZE  MODIFIED
  css/                                                    2026-12-01 10:22
  img/                                                    2026-12-01 10:22
▶ about.html                                      2.1 KB  2026-12-02 16:05
  index.html                                      4.0 KB  2026-12-03 08:41
═══════════════════════════════════════════════════════════════════════════
 URL  http://127.0.0.1:8080/about.html
      enter opens it in the browser
 Last request: 08:41:12 GET /css/site.css 200
 ↑↓ move  ←→ up/into  enter open  s serve this folder  o browser  / filter …
```

- **Serve only what you ask for:** browsing never changes what is served.
- **Live reload:** save a page and it reloads; save a stylesheet and it's
  swapped in place.
- **See every request:** failures stay on screen, and `L` shows the log.
- **Safe by default:** listens on 127.0.0.1 only, blocks DNS rebinding, and
  never serves hidden files or symlinks that lead out of the folder.
- **One binary, no dependencies:** runs on macOS, Linux, Windows and
  FreeBSD.

The current version is **1.0.0 "First Release"**: see
[what's new](CHANGELOG.md), or press `w` in the program.

## Install

**Download** the archive for your system from the
[latest release](https://github.com/colboycolinmeeks/kooperserver/releases/latest),
unpack it and put `ks` (`ks.exe` on Windows) somewhere on your `PATH`:

| System | File |
|---|---|
| Linux (x86-64 / ARM) | `ks-1.0.0-linux-amd64.tar.gz` / `ks-1.0.0-linux-arm64.tar.gz` |
| macOS (Intel / Apple silicon) | `ks-1.0.0-darwin-amd64.tar.gz` / `ks-1.0.0-darwin-arm64.tar.gz` |
| Windows (x86-64 / ARM) | `ks-1.0.0-windows-amd64.zip` / `ks-1.0.0-windows-arm64.zip` |
| FreeBSD (x86-64) | `ks-1.0.0-freebsd-amd64.tar.gz` |

```sh
tar -xzf ks-1.0.0-linux-amd64.tar.gz
sudo install ks-1.0.0-linux-amd64/ks /usr/local/bin/
ks --version
```

`SHA256SUMS` on the release page lists the checksum of every archive
(`sha256sum -c SHA256SUMS --ignore-missing`). The binaries aren't signed, so
macOS may refuse to open one downloaded with a browser; allow it under
**System Settings → Privacy & Security**, or run
`xattr -d com.apple.quarantine ks`.

**With Go** (1.27 or later):

```sh
go install github.com/colboycolinmeeks/kooperserver/cmd/ks@latest
```

**From source:**

```sh
git clone https://github.com/colboycolinmeeks/kooperserver.git
cd kooperserver
make                 # builds bin/ks
./bin/ks ~/sites/blog
make install         # or install it into $GOBIN (or $GOPATH/bin)
```

Copying the URL (`y`, `Y`) uses `pbcopy` on macOS and `clip.exe` on
Windows; on Linux and FreeBSD, install `wl-clipboard`, `xclip` or `xsel`.

## Usage

```sh
ks                      # browse from the current folder; serve nothing yet
ks ~/sites/blog         # serve a folder and open it
ks ~/sites/blog/a.html  # serve the folder a.html is in, and open a.html
ks -s --port 3000       # serve the current folder on port 3000, no UI
```

**Browsing never changes what is served.** Go into folders, go up as far
as you like (`←`), jump home (`~`): the server keeps serving whatever it
was serving, or nothing. The line above the list shows where you are, and
`● served` marks the folder being served. Something is served
only when you ask:

- naming a folder or file on the command line;
- `s`, which serves the folder you're in (and opens it in the browser,
  unless you passed `--no-open`);
- `enter` on a file, or `o` on anything, which opens it in the browser,
  first serving its folder if it isn't already being served. If that
  would replace a folder you're already serving, the hint says so and the
  key has to be pressed twice.

`x` stops serving.

Failed requests (a missing stylesheet, say) stay on the status line until
you press a key, even while other requests succeed, and the title counts
them for the folder being served. The browser's own request for a
missing `/favicon.ico` doesn't count. Until something is served, the server answers every
request with a page saying so.

**Live reload.** Save a file the page uses and the page reloads; save a
stylesheet and the new one is swapped in without a reload, keeping your
scroll position. ks only checks the files the browser actually loaded, a
few times a second while a page is open, so big folders cost nothing.
It adds one `<script>` tag to HTML pages and keeps URLs under `/__ks/`
for itself. `--no-reload` turns it off and sends pages exactly as they
are on disk. Switching or stopping the served folder reloads open pages
too, so a tab showing "nothing served" turns into your site when you
press `s`.

When a folder is served:

- A folder's URL serves its **index.html**, or else its **index.htm**.
- A folder with neither gets a list of its files in the browser to choose
  from.

ks listens on `127.0.0.1:8080`. If that port is taken, it uses the next free
one (unless you gave `--port`). Files are sent with `Cache-Control: no-cache`
and an exact `ETag`: a reload always shows your latest edit, but files that
haven't changed come back as a short "not modified" reply instead of being
downloaded again.

## Keys

| Key | Action |
| --- | --- |
| `↑` `↓` / `j` `k`, `pgup` `pgdn`, `g` `G` | move |
| `→` / `l` | go into the folder under the cursor |
| `←` / `h` / `backspace` / `u` | go up a level |
| `enter` | open the file in the browser, or go into the folder |
| `o` | open what's under the cursor in the browser |
| `s` | serve the folder you're in |
| `x` | stop serving |
| `b` | open the served site's home page |
| `~` | go to your home folder |
| `a` | show and serve hidden files (names starting with `.`) |
| `r` | refresh |
| `c` | switch colours (blue / bw) |
| `w` | what's new in this version |
| `?` | help: every key, and the version and build |
| `/` | filter the list by name as you type (`enter` keeps it, `esc` clears it) |
| `y` | copy the URL of what's under the cursor |
| `Y` | copy its address on your network (with `--host 0.0.0.0`) |
| `L` | request log: the last 500 requests, newest first (`f` failures only, `L` or `esc` back) |
| `q` | quit |

## Options

Options can go before or after the folder. `ks --help` shows all of this.

| Option | Meaning |
| --- | --- |
| `-p`, `--port N` | port to listen on (default 8080; if taken, the next free one, unless you gave `--port`; 0 picks any) |
| `--host ADDR` | address to listen on (default 127.0.0.1; `0.0.0.0` shares the site on your network, and the title shows its network address) |
| `--allow-host NAMES` | more host names to answer to, comma-separated; `.example.com` allows a domain and everything under it, `*` allows all (see Safety) |
| `-n`, `--no-open` | don't open the browser |
| `-s`, `--serve` | serve the folder (default: the current one) without the UI, logging requests to stdout |
| `-a`, `--all` | show and serve hidden files |
| `--follow-links` | serve through symlinks that lead out of the served folder (off by default) |
| `--no-reload` | turn off live reload |
| `--spa` | single-page apps: send the site's index page for any page URL without a file |
| `--theme NAME` | `blue` (default) or `bw` |
| `-v`, `--version` | print the version, release and build information (see [Versions](#versions)) |
| `-h`, `--help` | show the full help: options, keys, environment, examples, exit status |

Environment: `KS_HOST`, `KS_ALLOW_HOST` and `KS_THEME` set the defaults
for `--host`, `--allow-host` and `--theme`; `KS_BROWSER` picks the browser, e.g.
`KS_BROWSER="firefox --new-tab"` (`{url}` marks where the URL goes, if not
at the end).

## Safety

ks is for development, not production.

- **Only what you ask for is served.** By default ks listens on 127.0.0.1
  only, and serves nothing until you choose a folder.
- **Broad folders take two presses.** Serving your home folder, a folder
  above it, or the top of a disk needs the key pressed twice, and the title
  warns while it is served. With `--serve`, ks prints a warning.
- **Web pages can't read your files (DNS rebinding).** A page on another
  site can point its own domain at your machine and try to read what ks
  serves. ks only answers requests addressed to `localhost`,
  `*.localhost` or an IP address, and refuses other host names with 403.
  To use another name, such as a tunnel, allow it: `--allow-host
  .ngrok-free.app`.
- **Listings stay out of search engines.** If ks is reached through a
  tunnel, its own pages (folder listings and "nothing served") tell search
  engines not to index them or follow their links, with both an
  `X-Robots-Tag` header and a `<meta name="robots">` tag. Your own pages
  and files are sent unchanged, so your site's SEO is up to you.
- **Hidden files** (`.git`, `.env`, …) are neither listed nor served unless
  you pass `--all` or press `a`. `.well-known` is always served.
- **Symlinks** can't reach outside the served folder, unless you start ks
  with `--follow-links` (useful when a site links in shared assets).
  Links inside the folder always work. The list shows where each link
  goes, and anything behind a link that won't be served says so.
- Only `GET` and `HEAD` are allowed, and every response carries
  `X-Content-Type-Options: nosniff`, so files are never shown as a type
  their extension doesn't say.

## Versions

`ks --version` prints the version, the release name and the build:

```
$ ks --version
Kooper Server 1.0.0 "First Release"
A local web development server with a terminal UI.

  Version:     1.0.0
  Release:     First Release
  Released:    2026-12-05
  Commit:      0123456789ab
  Built:       2026-12-05T12:00:00Z
  Go:          go1.27.4
  Platform:    linux/amd64

Copyright 2026 Colin Meeks. Licensed under the Apache License 2.0.
Source, releases and issues: https://github.com/colboycolinmeeks/kooperserver
```

In the program, the version is in the title bar and in the message shown at
start; `w` shows what's new and `?` shows the help with the same build
details. The browser's "nothing served" page and folder listings show the
version too. Every release is listed in [CHANGELOG.md](CHANGELOG.md).

## Building

Needs Go 1.27 or later. `make help` lists every target.

```sh
make            # build bin/ks
make run ARGS=~/sites/blog
make serve ARGS=~/sites/blog   # without the UI
make check      # gofmt check, vet, tests with the race detector (what CI runs)
make install    # install ks into $GOBIN or $GOPATH/bin
make release    # cross-compile for macOS, Linux, Windows and FreeBSD into dist/
make package    # release archives, SHA256SUMS and release notes in dist/
make docs       # regenerate CHANGELOG.md and THIRD_PARTY_LICENSES.md
```

[docs/development.md](docs/development.md) describes the code layout, the
tests and how releases are made; [docs/implementation.md](docs/implementation.md)
explains how ks works inside and why.

## Contributing

Bug reports, ideas and pull requests are welcome: see
[CONTRIBUTING.md](CONTRIBUTING.md). Please report security problems
privately, as described in [SECURITY.md](SECURITY.md).

## Licence

Kooper Server is licensed under the [Apache License 2.0](LICENSE).
Copyright 2026 Colin Meeks. The `ks` binary includes open source modules
under their own licences, listed in
[THIRD_PARTY_LICENSES.md](THIRD_PARTY_LICENSES.md).
