// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package app

import (
	"bytes"
	"flag"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/colboycolinmeeks/kooperserver/internal/version"
)

func TestRunUsageErrors(t *testing.T) {
	cases := []struct {
		args []string
		code int
		want string
	}{
		{[]string{"--version"}, exitOK, "Kooper Server " + version.String() + "\n" + version.Tagline + "\n\n  Version:     " + version.Version},
		{[]string{"-version"}, exitOK, "  Release:     " + version.ReleaseName()},
		{[]string{"-v"}, exitOK, "Licensed under the Apache License 2.0"},
		{[]string{"--release-notes"}, exitOK, "**Kooper Server " + version.Version + " — "},
		{[]string{"--release-notes", "0.0.1"}, exitError, "no release notes for version"},
		{[]string{"--changelog"}, exitOK, "# Changelog"},
		{[]string{"--help"}, exitOK, "Usage:\n  ks [options] [folder | file]"},
		{[]string{"-h"}, exitOK, "Exit status:"},
		{[]string{"--nope"}, exitUsage, "flag provided but not defined: -nope\nRun 'ks --help' for usage."},
		{[]string{"a", "b"}, exitUsage, "give one folder or file, not 2"},
		{[]string{"--port", "70000"}, exitUsage, "--port must be"},
		{[]string{"--theme", "pink"}, exitUsage, "unknown theme"},
		{[]string{filepath.Join(t.TempDir(), "missing")}, exitError, "missing"}, // the OS words the rest
	}
	for _, c := range cases {
		var out, errOut bytes.Buffer
		code := Run(c.args, &out, &errOut)
		if code != c.code {
			t.Errorf("Run(%q) = %d, want %d", c.args, code, c.code)
		}
		if all := out.String() + errOut.String(); !strings.Contains(all, c.want) {
			t.Errorf("Run(%q) output lacks %q:\n%s", c.args, c.want, all)
		}
	}
}

func TestHelpAndVersionGoToStdout(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"--version"}} {
		var out, errOut bytes.Buffer
		Run(args, &out, &errOut)
		if out.Len() == 0 || errOut.Len() != 0 {
			t.Errorf("%q: %d bytes to stdout, %q to stderr", args, out.Len(), errOut.String())
		}
	}
	var out bytes.Buffer
	Run([]string{"--help"}, &out, io.Discard)
	if !strings.HasPrefix(out.String(), "Kooper Server "+version.String()+" — ") || strings.Contains(out.String(), "%!") {
		t.Errorf("help header or formatting is wrong:\n%s", out.String()[:80])
	}
}

// Every flag ks accepts must be documented in --help.
func TestHelpDocumentsEveryFlag(t *testing.T) {
	var out bytes.Buffer
	printHelp(&out)
	help := out.String()
	fs, _ := newFlagSet(io.Discard)
	fs.VisitAll(func(f *flag.Flag) {
		// The name, then its argument or description, or a line break.
		found := strings.Contains(help, "--"+f.Name+" ") || strings.Contains(help, "--"+f.Name+"\n")
		if len(f.Name) == 1 {
			found = strings.Contains(help, "-"+f.Name+", --")
		}
		if !found {
			t.Errorf("--help doesn't document %s", f.Name)
		}
	})
}

func TestParseInterspersed(t *testing.T) {
	cases := []struct {
		args []string
		pos  string
		port int
		n    bool
	}{
		{[]string{"-n", "dir"}, "dir", 8080, true},
		{[]string{"dir", "-n", "--port", "9000"}, "dir", 9000, true},
		{[]string{"-p", "1", "dir", "-n"}, "dir", 1, true},
		{[]string{"--", "-weird-name"}, "-weird-name", 8080, false},
		{[]string{"-n", "--", "dir", "-p", "5"}, "dir -p 5", 8080, true},
	}
	for _, c := range cases {
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		port := fs.Int("port", 8080, "")
		fs.IntVar(port, "p", 8080, "")
		n := fs.Bool("n", false, "")
		pos, err := parseInterspersed(fs, c.args)
		if err != nil {
			t.Errorf("%q: %v", c.args, err)
			continue
		}
		if strings.Join(pos, " ") != c.pos || *port != c.port || *n != c.n {
			t.Errorf("%q: args %q port %d n %v", c.args, pos, *port, *n)
		}
	}
}

func TestResolveTarget(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "page.html")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	root, start, err := resolveTarget(dir)
	if err != nil || root != dir || start != "" {
		t.Errorf("folder: %q %q %v", root, start, err)
	}
	root, start, err = resolveTarget(file)
	if err != nil || root != dir || start != file {
		t.Errorf("file: %q %q %v", root, start, err)
	}
}
