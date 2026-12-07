# Development

## Building and testing

You need Go (see `go.mod`; Go downloads a newer toolchain automatically if
needed) and `make`. Run `make help` for every target.

| Target | What it does |
|---|---|
| `make` / `make build` | Build `bin/ks`, stamping the build date (the version comes from `internal/version/version.go`) |
| `make run ARGS=~/sites/blog` | Build and run (default: the current folder) |
| `make serve ARGS=~/sites/blog` | Build and serve without the UI, logging requests |
| `make debug` | Build with debug symbols and the race detector |
| `make test` / `make test-race` | Run the tests |
| `make cover` | Coverage summary, plus `coverage.html` |
| `make check` | Format check, `go vet`, staticcheck and the tests with the race detector, as CI runs them |
| `make fmt` / `make lint` | `gofmt`; `go vet` and staticcheck (pinned in the Makefile, fetched by `go run`; `staticcheck.conf` also checks that doc comments start with the name they describe) |
| `make docs` | Regenerate `CHANGELOG.md` and `THIRD_PARTY_LICENSES.md` |
| `make licenses` | Regenerate just `THIRD_PARTY_LICENSES.md` (run it after changing dependencies) |
| `make version` | Print the version that will be built |
| `make release` | Cross-compile into `dist/` for Linux, macOS, Windows and FreeBSD |
| `make package` | `make release`, then archives, `SHA256SUMS` and `RELEASE_NOTES.md` in `dist/` (what GitHub releases publish) |
| `make install` / `make uninstall` | Install `ks` into `$GOBIN` (or `$GOPATH/bin`), or remove it |
| `make clean` | Remove build output |

`CHANGELOG.md` and `THIRD_PARTY_LICENSES.md` are generated. Tests (and CI)
fail if they don't match the code, so run `make docs` after changing release
notes or dependencies. Every Go file must start with the licence header (see
[CONTRIBUTING.md](../CONTRIBUTING.md#code-style)).

## Layout

```
cmd/ks/main.go        entry point: calls app.Run
internal/app/         flags, --help, --version, exit codes, the --serve mode, starting the server and UI
internal/server/      the HTTP server: serving files, listings, the host check, live reload, addresses
internal/ui/          the Bubble Tea screen: model, keys, drawing, themes, help and What's new
internal/desktop/     opening the browser; copying to the clipboard
internal/textutil/    making text safe for the terminal; fitting it to columns
internal/version/     the version, release notes, --version text, CHANGELOG generation
internal/testutil/    helpers shared by tests
scripts/              third-party licence generation
docs/                 this file and the implementation notes
```

The server knows nothing about the UI: the UI holds a `*server.Server` and
changes what it serves with `SetRoot`, and the server reports each request
through its `OnRequest` callback. [implementation.md](implementation.md)
describes each package and the design decisions in detail.

## Testing

Each package has its own tests, next to the code.

- **The server** is an `http.Handler`, so `internal/server` tests send it
  requests with `httptest` and check the status, headers and body. They
  build sites in temporary folders with `testutil.WriteFiles`.
  `TestLiveReloadEndToEnd` runs a real `httptest.Server` and reads the
  event stream.
- **The UI** is a Bubble Tea model, so it can be tested without a terminal:
  build one with `testModel`, send it keys with `press(m, "down", "enter")`,
  and check its fields or what `View()` returns (`ansi.Strip` removes the
  colours). `apply` runs any command a key returns, such as a background
  folder read, and feeds the result back, as Bubble Tea would. `testModel`
  replaces the browser and clipboard with functions that record what they
  were given.
- **The command** is `app.Run(args, stdout, stderr)`, which returns the exit
  code, so tests call it with their own arguments and buffers.
  `TestHelpDocumentsEveryFlag` fails if an option is missing from `--help`.

Tests that need symlinks skip themselves where they can't be made (Windows
without developer mode).

## Versions and releases

The version is `Version` in [internal/version/version.go](../internal/version/version.go),
and `Releases` in the same file holds the notes for every release, newest
first. Those notes are shown by **What's new** (`w`), and generate
`CHANGELOG.md` and the GitHub release description. `ks --version` prints the
version with the commit and date the binary was built from (the commit is
recorded by Go; the build date is stamped by the Makefile with `-ldflags`).

To make a release:

1. Bump `Version` and add an entry at the top of `Releases` with the
   version, a name, today's date and the notes.
2. Update the version in `README.md`: the release badge, the "current
   version" line and the download table. `TestReadmeMentionsVersion` checks
   the badge.
3. Run `make docs` and `make check`, and commit.
4. Tag and push:

   ```sh
   git tag -a v1.0.1 -m "Kooper Server 1.0.1"
   git push origin main v1.0.1
   ```

The [Release workflow](../.github/workflows/release.yml) checks that the tag
matches `Version`, runs `make check`, builds every platform with
`make package`, and publishes a GitHub release with the archives,
`SHA256SUMS` and the release notes.

Release archives are named `ks-VERSION-OS-ARCH.tar.gz` (`.zip` for Windows)
and hold the binary with `README.md`, `CHANGELOG.md`, `LICENSE`, `NOTICE`
and `THIRD_PARTY_LICENSES.md`.
