# How Kooper Server works

This describes how ks is put together and why it does things the way it
does. [development.md](development.md) covers building, testing and the
package layout.

## Browsing and serving are separate

The one idea behind ks: **moving around never changes what is served.** The
UI lists any folder on disk; the server serves only the folder you asked for,
or nothing. Something is served only when you:

- name a folder or file on the command line;
- press `s`, which serves the folder you're in;
- press `enter` on a file, or `o`, which opens it in the browser, first
  serving its folder if it isn't served.

The UI (`internal/ui`) holds a `*server.Server` and calls `SetRoot` to
change what it serves; `SetRoot("")` serves nothing. The server reports each
request through `OnRequest`, which the app turns into a `ui.RequestMsg` sent
to the Bubble Tea program. `Send` blocks until the UI takes the message, so
it runs in its own goroutine: a request never waits for the screen.

### Confirmations

Two cases take the same key pressed twice in a row (`mayServe` in
`internal/ui/model.go`); the first press explains, any other key cancels:

- **A broad folder**: your home folder, a folder above it, or the top of a
  disk (`server.BroadFolder`). One key would otherwise share everything in
  it. While one is served, the title says "⚠ everything below it"; naming
  one on the command line serves it (that was explicit), and `--serve`
  prints a warning.
- **A switch you didn't name**: `enter` or `o` on something outside the
  served folder would replace it, and open tabs of the first site would stop
  loading. `s` names the folder, so it switches at once, and says what it
  replaced.

## The server

`internal/server` is a plain `http.Handler`. On every request it:

1. Sets `Cache-Control: no-cache` and `X-Content-Type-Options: nosniff`.
2. Checks the host name (below), and refuses anything but `GET` and `HEAD`.
3. Answers ks's own URLs under `/__ks/` (live reload).
4. With nothing served, sends the "nothing served" page with a 503.
5. Otherwise looks the path up in the served folder and sends the file, the
   folder's `index.html` or `index.htm`, or a listing of the folder.

### Staying inside the folder

Paths are looked up through `os.Root` (`os.OpenRoot(dir).FS()`), which
refuses `..` and any symlink that resolves outside the folder, so a link to
`/etc` can't be followed. With `--follow-links` the server uses
`os.DirFS`, which follows links anywhere but still refuses `..`.

The UI follows the same rule, so it never shows a URL that would 404:
`LinksOutside` compares real paths after resolving links, and anything
reached through a link out of the served folder is marked "not served". The
browser's listing leaves out links it can't serve.

Hidden files (names starting with `.`, apart from `.well-known`) are
neither listed nor served unless `--all` or `a` turns them on.

### DNS rebinding

A web page on another site can point its own domain at 127.0.0.1 and then
read whatever a local server serves, because the browser treats that as the
page's own site. Such a request always carries the attacker's domain in its
`Host` header. `hostAllowed` answers only `localhost`, `*.localhost` and IP
addresses (any IP, so `--host 0.0.0.0` still works from the network), plus
names given with `--allow-host`: a leading `.` allows a domain and
everything under it, and `*` allows any name. Everything else gets a 403
that names the option to use. The check applies whatever `--host` is,
because rebinding works against a LAN address too.

### Caching

Files are sent with `Cache-Control: no-cache`: the browser may keep a copy
but must check with ks before using it. Every file gets an `ETag` built from
its exact modification time (in nanoseconds) and size. `Last-Modified` alone
counts whole seconds, so a file saved twice within a second (common with
build tools) would wrongly come back as `304 Not Modified`. Go checks
`If-None-Match` before `If-Modified-Since`, so an edit always shows, and an
unchanged file comes back as a short 304 instead of being downloaded again.

### Folder listings and ks's own pages

A folder without an index page gets a listing, drawn with `html/template`
in the same colours as the blue theme. Links are `./` plus the escaped
name, so a name such as `a:b` isn't read as a URL scheme. The listing and
the "nothing served" page show the version, and carry
`X-Robots-Tag: noindex, nofollow` and a matching `<meta name="robots">`
tag, in case ks is reached through a tunnel. The site's own pages are sent
unchanged.

### Single-page apps

With `--spa`, a request for a missing path that asks for HTML
(`Accept: text/html`) gets the top index page, so a client-side router can
handle a reloaded deep link. Missing scripts and images still get 404, and
hidden files stay hidden.

## Live reload

`internal/server/reload.go`. Rather than watching the folder, which on
macOS needs an open file for every file watched and fails on big trees, ks
remembers each file it sends (up to 1,000; past that the oldest is
dropped). While at least one page is listening, it checks those files every
250 ms with `os.Stat`. The cost is the size of the page, not the folder: a
huge `node_modules` costs nothing, there is no file-watching library, and it
works the same on every system.

- HTML pages, listings and the "nothing served" page get
  `<script src="/__ks/reload.js">`, added before the last `</body>`. The
  script listens on `/__ks/events`, a server-sent event stream.
- A burst of saves (a build, an editor writing a temporary file then
  renaming it) is held until a check finds nothing new, but never for more
  than a second, so the page reloads once.
- If every changed file is a stylesheet, the script swaps those `<link>`
  tags for new URLs, keeping the scroll position and page state; anything
  else reloads the page.
- Changing or stopping the served folder sends a reload to every page, so a
  tab showing "nothing served" turns into the site when you press `s`.
- Pages with the script get their own `ETag` variant, so a copy cached
  under `--no-reload` isn't reused, or the reverse.
- ks's own `/__ks/` requests aren't counted or logged, still pass the host
  check, and end at once on quit (`Server.Close`), so shutdown doesn't wait
  for open streams.

## The terminal UI

`internal/ui` is a Bubble Tea model.

- **Folders are read in the background** (`readDir`), so a huge folder or a
  slow network drive never freezes the screen. The current folder stays on
  screen, with "reading…" on the location line, until the read finishes.
  Reads are numbered and only the latest is used, so a slow folder that
  answers late can't replace one you've since moved to.
- **Failed requests** (status 400 or above, apart from the browser's own
  request for a missing `/favicon.ico`) stay on the status line until a key
  is pressed, with a count of any more since. The title counts failures for
  the folder being served. `L` shows the last 500 requests, newest first.
- **The help (`?`) and What's new (`w`)** are a scrollable `textView` drawn
  over everything; `{braces}` in their text are highlighted. What's new
  comes from `version.Releases`; the help starts with `version.Report`.
- **Everything drawn passes through `textutil.Clean`**, which replaces
  control characters and invalid UTF-8 with `?`. File names can contain
  escape sequences that would otherwise rewrite the screen.
- **Themes** use the fixed part of the 256-colour palette (16–255), which
  terminal colour schemes don't remap, so `blue` looks the same everywhere;
  `bw` uses the terminal's own colours.

## Sharing on the network

With `--host 0.0.0.0` (or any all-interfaces address), `NetworkURL` picks
the address other machines can use: 192.168/16 first, then 10/8, then other
private ranges (container bridges such as 172.17/16 last), skipping
loopback and link-local. The title shows it and `Y` copies URLs with it.

## Opening the browser and the clipboard

`internal/desktop` runs `open` on macOS, `rundll32 url.dll,FileProtocolHandler`
on Windows (not `cmd /c start`, which treats `&` in a URL as an operator)
and `xdg-open` elsewhere, or the command in `KS_BROWSER`. The clipboard
uses `pbcopy`, `clip.exe`, `wl-copy` (under Wayland), `xclip` or `xsel`.

## Versions

`internal/version` holds `Version`, the release notes for every version,
and `Report`, the text `ks --version` prints. The build date is stamped by
the Makefile through `-ldflags -X`; the commit comes from the VCS
information Go records in the binary. `ks --release-notes` and
`ks --changelog` (not in `--help`) print Markdown for the GitHub release and
`CHANGELOG.md`, so the notes are written once.
