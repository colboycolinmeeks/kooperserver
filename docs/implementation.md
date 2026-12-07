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
2. Checks the host name and refuses requests from other sites (below), and
   refuses anything but `GET` and `HEAD`.
3. Answers ks's own URLs under `/__ks/` (live reload).
4. With nothing served, sends the "nothing served" page with a 503.
5. Otherwise looks the path up in the served folder and sends the file, the
   folder's `index.html` or `index.htm`, or a listing of the folder.

### Staying inside the folder

Paths are looked up through `os.Root` (`os.OpenRoot(dir).FS()`), which
refuses `..` and any symlink that resolves outside the folder, so a link to
`/etc` can't be followed. With `--follow-links` the server uses
`os.DirFS`, which follows links anywhere but still refuses `..`. Both
choices are made in one place, `Server.siteFS`.

The UI asks the server rather than repeating its rule, so it never shows a
URL that would 404: `Server.BehindLink` looks a path up through `siteFS`,
just as a request would, and anything reached through a link out of the
served folder is marked "not served". `TestBehindLink` checks its answers
against the server's own, with and without `--follow-links`. The
browser's listing leaves out links it can't serve.

Hidden files (names starting with `.`, apart from `.well-known`) are
neither listed nor served unless `--all` or `a` turns them on.

On Windows a file can have other names, which `windowsAlias` refuses so
they can't get round that rule: a part of the path with `~` must be a real
name in its folder (not an 8.3 short name, such as `ENV~1` for `.env`),
and a part with `:` (a named stream, `.env::$DATA`) or `\` (a separator
on Windows, which `hasHiddenPart` would miss) is refused outright. It runs
only on Windows: elsewhere those are ordinary characters.
`server_windows_test.go` checks it against real short names on the CI's
Windows runner.

### Like a static host

Two rules match how GitHub Pages, Netlify, Cloudflare Pages and Vercel
serve a site, so it behaves the same before and after it's deployed:

- **Clean URLs:** a path with nothing at it, not ending in `/`, serves the
  `.html` file of that name (`/about` → `about.html`). It applies only
  when nothing is there, so it can't hide a file or folder; `/about/` is
  left alone because the page's relative links would resolve from the
  wrong folder.
- **`404.html`:** a path with no file (or a hidden one) is answered by
  `notFound`, which sends the site's top-level `404.html` with status 404,
  with the reload script, or else a plain 404. With live reload it watches
  both `404.html` and the missing file, so the page turns into the real
  one when you create it.

### Proxy

`--proxy PATH=URL` (`internal/server/proxy.go`) sends requests under a
path to another server with `httputil.ReverseProxy`, so a site and its API
share an origin. The path is matched cleaned and by whole parts (`/api`
covers `/api/x` but not `/apis`); the longest wins. The full path is kept,
after any path in the target, and the target's host name is sent, as most
servers expect, with `X-Forwarded-*` headers. All methods and WebSockets
pass. The host check and the cross-site check come first; a cross-site
form `POST` doesn't count as opening ks, so it can't reach the API. The
answer is passed on untouched: ks adds none of its own headers or script.
Errors become a 502 naming the target, never output on the terminal,
where the UI is drawn. `/` alone and `/__ks/` can't be proxied.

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

### Requests from other sites

The host check stops other sites *reading* ks's answers, but a page on any
site can still make the browser load files from ks into it: an `<img>`
that loads or fails tells it whether a file exists, a `<script>` runs your
JavaScript in its page, where it can read what the script defines, and a
frame shows your pages in its own. Browsers mark each request with who
asked for it, in `Sec-Fetch-Site`, which pages can't change. `crossSite`
refuses `cross-site` requests with a 403, apart from top-level navigations
(`Sec-Fetch-Mode: navigate`, `Sec-Fetch-Dest: document`), so a link or a
bookmark to ks still opens it. `same-site` requests pass, such as a page on
`localhost:3000` loading from `localhost:8080`; so do requests without the
header (curl). For browsers too old to send it, every response carries
`Cross-Origin-Resource-Policy: same-site`, which stops another site using
the response. `--allow-cross-site` turns both off.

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
  `<script src="/__ks/reload.js">`, added before the last `</body>`. Other
  files opened in a tab by themselves get a viewer page that carries the
  script (`internal/server/viewer.go`): images are shown in an `<img>`,
  fitted to the window with a click for full size, and anything else in a
  frame. The viewer defines `window.__ksReload`, which the script calls
  instead of reloading the page, so a change reloads only the file: the
  frame keeps its scroll position, and the image is fetched again.
- The script listens on `/__ks/events`, a server-sent event stream,
  through one `SharedWorker` (`/__ks/worker.js`) for all the tabs on the
  server. Browsers allow only 6 connections to a server over HTTP/1.1, and
  a stream holds one open, so a stream per tab left the 7th tab unable to
  load. Without `SharedWorker` (Chrome on Android), or if the worker can't
  start, each page opens its own stream. The worker's URL carries the
  version, so a new ks doesn't talk to an old worker.
- A file is reported under every URL it was sent for (up to 64 a file):
  `/` and `/index.html`, or every route of an `--spa` app.
- Each tab acts only on changes to files it loaded: its own URL, plus
  every file the browser's Resource Timing records. Editing one page
  doesn't reload the others. If that record may be incomplete (250 or
  more entries before the script ran, or no `PerformanceObserver`), every
  change counts.
- A burst of saves (a build, an editor writing a temporary file then
  renaming it) is held until a check finds nothing new, but never for more
  than a second, so the page reloads once.
- If every changed file the page uses is a stylesheet it links to, the
  script swaps those `<link>` tags for new URLs, keeping the scroll
  position and page state; anything else, such as a stylesheet pulled in
  by `@import`, reloads the page.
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
- **The footer fits the window.** It shows whole keys only, the most used
  first, as many as fit, and always ends with `m menu` and `q quit`. `m`
  opens a menu of every action (`internal/ui/menu.go`), drawn over the
  list with `ansi.Truncate`/`TruncateLeft`, which keep the colours either
  side of it; it scrolls when the window is short. Choosing an item runs
  its key through `handleKey`, so the menu does exactly what the key does.
  `TestMenu` also checks that the menu and the help list the same keys.
- **The help (`?`) and What's new (`w`)** are a scrollable `textView` drawn
  over everything; `{braces}` in their text are highlighted. Long lines
  wrap to the window (`wrapLine`), indented under a bullet's text, with a
  highlight that runs over a break closed and reopened, so nothing is cut
  off on a small screen. What's new
  comes from `version.Releases`; the help starts with `version.Report`.
- **Everything drawn passes through `textutil.Clean`**, which replaces
  control characters and invalid UTF-8 with `?`. File names can contain
  escape sequences that would otherwise rewrite the screen.
- **Live reload's state is shown.** Each event stream begins with its
  number (a `ks-stream` event), and whoever holds it, the shared worker or
  a page on its own, reports how many pages it carries to
  `/__ks/pages?stream=ID&n=PAGES&seq=N`; a report numbered no higher than
  the last is late and ignored, and a stream that hasn't reported counts
  as one page. `Reloader.Pages` adds them up, and `OnPages` tells the UI to
  redraw the title (`live: 2 pages`); `OnChange` gives it the files each
  change was sent for, for the status line. With `--serve`, both go to the
  log. In the browser, the script logs to the console when it connects,
  loses touch with ks, and acts on a change.
- **Themes** use the fixed part of the 256-colour palette (16–255), which
  terminal colour schemes don't remap, so `blue` looks the same everywhere;
  `bw` uses the terminal's own colours.

## Sharing on the network

With `--host 0.0.0.0` (or any all-interfaces address), `NetworkURL` picks
the address other machines can use: 192.168/16 first, then 10/8, then other
private ranges (container bridges such as 172.17/16 last), skipping
loopback and link-local. The title shows it and `Y` copies URLs with it.
`--host` set to one of the machine's own LAN addresses counts too
(`networkBase`).

`Q` shows the same address as a QR code (`internal/ui/qr.go`), encoded by
`rsc.io/qr` at the lowest error correction, which keeps it smallest. It is
drawn two modules to a character cell (`▀`, `▄`, `█`), light on dark, in
explicit colours, so it scans the right way round even on a light
terminal theme; with no colours, a dark terminal still shows it right. The
margin is the standard 4 modules, or 2 if 4 doesn't fit; if neither fits,
it says how big the window must be. `TestQRCode` reads the modules back
from the screen and checks them against the code.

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
