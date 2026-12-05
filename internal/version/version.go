// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package version holds the release number, the release notes shown under
// "What's new", and the build information printed by `ks --version`.
package version

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"
)

// Version is the Kooper Server release number (semantic versioning).
// Bump it, and add an entry at the top of Releases, for every release. The
// Makefile reads it from this file.
const Version = "1.0.0"

// AppName is the program's name as shown to people.
const AppName = "Kooper Server"

// Tagline says what the program is, under its name.
const Tagline = "A local web development server with a terminal UI."

// RepoURL is the project's home on GitHub.
const RepoURL = "https://github.com/colboycolinmeeks/kooperserver"

// BuildDate is set at build time by the Makefile
// (-ldflags "-X github.com/colboycolinmeeks/kooperserver/internal/version.BuildDate=...").
var BuildDate = ""

// Release describes one version for the "What's new" screen.
type Release struct {
	Version string
	Name    string
	Date    string
	Notes   []string // {braces} highlight text in the viewer, `code` in Markdown
}

// Releases lists every release, newest first. Releases[0] must be Version.
var Releases = []Release{
	{
		Version: "1.0.0",
		Name:    "First Release",
		Date:    "2026-12-05",
		Notes: []string{
			"The first public release of Kooper Server ({ks}).",
			"",
			"── Browse, then serve ──",
			"  • Browse folders anywhere on disk; browsing never changes what is served.",
			"  • {s} serves the folder you're in; {enter} on a file serves its folder and opens the file.",
			"  • {x} stops serving; {b} opens the served site; {o} opens what's under the cursor.",
			"  • A folder's URL serves its index.html or index.htm, or else lists its files.",
			"",
			"── Live reload ──",
			"  • Save a file the page loaded and the page reloads.",
			"  • Save a stylesheet and it's swapped in place, keeping your scroll position.",
			"  • Only the files the browser loaded are checked, so big folders cost nothing.",
			"  • {--no-reload} sends pages exactly as they are on disk.",
			"",
			"── Requests ──",
			"  • Failed requests stay on the status line until you press a key, and the title counts them.",
			"  • {L} shows the last 500 requests, newest first; {f} shows only failures.",
			"  • {--serve} serves without the UI and logs each request to stdout.",
			"",
			"── Sharing ──",
			"  • {--host 0.0.0.0} shares the site on your network and shows its address there.",
			"  • {y} copies the URL under the cursor; {Y} copies its network address.",
			"  • {--allow-host} lets tunnels such as ngrok through the host-name check.",
			"",
			"── Safe by default ──",
			"  • Listens on 127.0.0.1 only, and serves nothing until you choose a folder.",
			"  • Blocks DNS rebinding: answers only to {localhost}, {*.localhost} and IP addresses.",
			"  • Hidden files aren't listed or served, and symlinks can't lead out of the folder.",
			"  • Serving your home folder or the top of a disk takes the key pressed twice.",
			"",
			"── Also ──",
			"  • {/} filters the list by name; {~} goes home; {a} shows hidden files.",
			"  • {--spa} serves the index page for any page URL without a file, for single-page apps.",
			"  • Two themes: {blue}, and {bw} with no colours, readable on any terminal colour scheme.",
			"  • {c} switches theme; {--theme} or $KS_THEME chooses the one to start with.",
			"  • Runs on macOS, Linux, Windows and FreeBSD.",
			"  • {w} shows these notes, {?} shows help and the version; {ks --version} on the command line.",
		},
	},
}

// ReleaseName is the name of the current release, e.g. "First Release".
func ReleaseName() string {
	for _, r := range Releases {
		if r.Version == Version {
			return r.Name
		}
	}
	return ""
}

// ReleaseDate is the date of the current release (YYYY-MM-DD).
func ReleaseDate() string {
	for _, r := range Releases {
		if r.Version == Version {
			return r.Date
		}
	}
	return ""
}

// String is the one-line version, e.g. `1.0.0 "First Release"`.
func String() string {
	if n := ReleaseName(); n != "" {
		return fmt.Sprintf("%s %q", Version, n)
	}
	return Version
}

// BuildInfo describes the binary: the git commit it was built from (when
// Go recorded it), the build date, the Go version and the platform.
type BuildInfo struct {
	Commit    string // short commit hash, "" if unknown
	Dirty     bool   // built from a working tree with uncommitted changes
	BuildDate string
	GoVersion string
	Platform  string
}

// GetBuildInfo collects the build information for this binary.
func GetBuildInfo() BuildInfo {
	bi := BuildInfo{BuildDate: BuildDate, GoVersion: runtime.Version(), Platform: runtime.GOOS + "/" + runtime.GOARCH}
	if info, ok := debug.ReadBuildInfo(); ok {
		// `go install …@version` records the module version but no git
		// details; a pseudo-version such as v1.0.1-0.2026…-abcdef123456
		// still names the commit.
		if v := info.Main.Version; v != "" && v != "(devel)" {
			bi.Commit = v + " (go install)"
		}
		for _, s := range info.Settings {
			switch s.Key {
			case "vcs.revision":
				bi.Commit = s.Value
				if len(bi.Commit) > 12 {
					bi.Commit = bi.Commit[:12]
				}
			case "vcs.modified":
				bi.Dirty = s.Value == "true"
			case "vcs.time":
				if bi.BuildDate == "" {
					bi.BuildDate = s.Value + " (commit time)"
				}
			}
		}
	}
	return bi
}

// Report is the multi-line text printed by `ks --version` and shown (with
// {braces} for highlighting) on the help screen.
func Report(braces bool) []string {
	hl := func(s string) string {
		if braces {
			return "{" + s + "}"
		}
		return s
	}
	unknown := func(s string) string {
		if s == "" {
			return "unknown"
		}
		return s
	}
	bi := GetBuildInfo()
	commit := unknown(bi.Commit)
	if bi.Dirty {
		commit += " (modified)"
	}
	return []string{
		AppName + " " + hl(String()),
		Tagline,
		"",
		"  Version:     " + hl(Version),
		"  Release:     " + unknown(ReleaseName()),
		"  Released:    " + unknown(ReleaseDate()),
		"  Commit:      " + commit,
		"  Built:       " + unknown(bi.BuildDate),
		"  Go:          " + bi.GoVersion,
		"  Platform:    " + bi.Platform,
		"",
		"Copyright 2026 Colin Meeks. Licensed under the Apache License 2.0.",
		"Source, releases and issues: " + RepoURL,
	}
}

// ReleaseNotesMarkdown renders the notes for version (the current Version
// if empty) as Markdown, for the GitHub release page.
func ReleaseNotesMarkdown(version string) (string, error) {
	if version == "" {
		version = Version
	}
	version = strings.TrimPrefix(version, "v")
	for _, r := range Releases {
		if r.Version == version {
			return fmt.Sprintf("**%s %s — %s** (%s)\n\n", AppName, r.Version, r.Name, r.Date) +
				notesMarkdown(r.Notes, "###"), nil
		}
	}
	return "", fmt.Errorf("no release notes for version %q in internal/version/version.go", version)
}

// ChangelogMarkdown renders every release as CHANGELOG.md (`make docs`).
func ChangelogMarkdown() string {
	var sb strings.Builder
	sb.WriteString("# Changelog\n\n")
	sb.WriteString("<!-- Generated by `make docs` (ks --changelog) from Releases in internal/version/version.go. Do not edit by hand. -->\n\n")
	sb.WriteString("All notable changes to " + AppName + " are listed here, newest first. The\n")
	sb.WriteString("same notes are shown in the program when you press **w** (What's new).\n")
	sb.WriteString("Versions follow [semantic versioning](https://semver.org); downloads are on\n")
	sb.WriteString("the [releases page](" + RepoURL + "/releases).\n")
	for _, r := range Releases {
		fmt.Fprintf(&sb, "\n## [%s](%s/releases/tag/v%s) — %s (%s)\n\n", r.Version, RepoURL, r.Version, r.Name, r.Date)
		sb.WriteString(notesMarkdown(r.Notes, "###"))
	}
	return sb.String()
}

// notesMarkdown converts release notes written for the viewer to Markdown:
// "── Title ──" lines become headings, "•" bullets become list items, and
// {braces} become code.
func notesMarkdown(notes []string, heading string) string {
	var sb strings.Builder
	for _, n := range notes {
		n = strings.NewReplacer("{", "`", "}", "`").Replace(n)
		t := strings.TrimSpace(n)
		switch {
		case strings.HasPrefix(t, "──"):
			fmt.Fprintf(&sb, "\n%s %s\n\n", heading, strings.TrimSpace(strings.Trim(t, "─ ")))
		case strings.HasPrefix(t, "•"):
			fmt.Fprintf(&sb, "- %s\n", strings.TrimSpace(strings.TrimPrefix(t, "•")))
		case t == "":
		default:
			fmt.Fprintf(&sb, "%s\n", t)
		}
	}
	return sb.String()
}

// WhatsNew renders Releases for the in-program viewer, with {braces} for
// highlighting.
func WhatsNew() []string {
	var out []string
	for i, r := range Releases {
		if i > 0 {
			out = append(out, "")
		}
		title := fmt.Sprintf("Version %s — %s (%s)", r.Version, r.Name, r.Date)
		out = append(out, "{"+title+"}", strings.Repeat("═", len([]rune(title))), "")
		out = append(out, r.Notes...)
	}
	return out
}
