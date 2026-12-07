// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package version

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestVersionAndReleases(t *testing.T) {
	if !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(Version) {
		t.Fatalf("Version %q is not MAJOR.MINOR.PATCH", Version)
	}
	if len(Releases) == 0 || Releases[0].Version != Version {
		t.Fatal("Releases[0] must describe the current Version")
	}
	seen := map[string]bool{}
	for _, r := range Releases {
		if seen[r.Version] || r.Name == "" || len(r.Notes) == 0 ||
			!regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`).MatchString(r.Date) {
			t.Fatalf("bad release entry %+v", r)
		}
		seen[r.Version] = true
	}
	if got := String(); got != Version+` "`+ReleaseName()+`"` {
		t.Fatalf("String() = %q", got)
	}
	rep := strings.Join(Report(false), "\n")
	for _, want := range []string{AppName + " " + Version, "Release:     " + ReleaseName(),
		"Released:    " + ReleaseDate(), "Platform:", "Go:", "Apache License 2.0", RepoURL} {
		if !strings.Contains(rep, want) {
			t.Fatalf("version report lacks %q:\n%s", want, rep)
		}
	}
	if strings.ContainsAny(rep, "{}") {
		t.Fatal("plain version report contains highlight braces")
	}
	if !strings.Contains(strings.Join(Report(true), "\n"), "{"+Version+"}") {
		t.Fatal("highlighted version report lacks {Version}")
	}
}

func TestReleaseNotesMarkdown(t *testing.T) {
	md, err := ReleaseNotesMarkdown("v" + Version)
	if err != nil {
		t.Fatal(err)
	}
	// A {highlight} in the current notes comes out as `code`.
	code := ""
	for _, n := range Releases[0].Notes {
		if _, rest, ok := strings.Cut(n, "{"); ok {
			if h, _, ok := strings.Cut(rest, "}"); ok {
				code = "`" + h + "`"
				break
			}
		}
	}
	if code == "" {
		t.Fatal("the current release notes have no {highlight} to check")
	}
	for _, want := range []string{"**" + AppName + " " + Version + " — " + ReleaseName() + "**", "\n### ", "\n- ", code} {
		if !strings.Contains(md, want) {
			t.Fatalf("release notes lack %q:\n%s", want, md)
		}
	}
	if strings.ContainsAny(md, "{}•") {
		t.Fatalf("release notes contain viewer markup:\n%s", md)
	}
	if _, err := ReleaseNotesMarkdown("0.0.1"); err == nil {
		t.Fatal("expected an error for an unknown version")
	}
}

func TestWhatsNew(t *testing.T) {
	got := strings.Join(WhatsNew(), "\n")
	if !strings.Contains(got, "{Version "+Version+" — "+ReleaseName()+" ("+ReleaseDate()+")}") {
		t.Fatalf("What's new lacks the current release:\n%s", got)
	}
}

func TestReadmeMentionsVersion(t *testing.T) {
	data, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), Version) {
		t.Fatalf("README.md does not mention version %s", Version)
	}
	// The release badge is static (shields.io can't read a private repo's
	// releases), so it must be updated with every release.
	if badge := "https://img.shields.io/badge/release-v" + Version + "-blue"; !strings.Contains(string(data), badge) {
		t.Fatalf("README.md release badge is not %s", badge)
	}
}

func TestChangelogUpToDate(t *testing.T) {
	data, err := os.ReadFile("../../CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != ChangelogMarkdown() {
		t.Fatal("CHANGELOG.md is out of date: run `make docs`")
	}
}
