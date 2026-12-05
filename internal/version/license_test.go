// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package version

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const spdxHeader = "// Copyright 2026 Colin Meeks\n// SPDX-License-Identifier: Apache-2.0\n"

// TestSourceLicenseHeaders checks that every Go file starts with the
// copyright and SPDX licence header.
func TestSourceLicenseHeaders(t *testing.T) {
	err := filepath.WalkDir("../..", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "dist" || d.Name() == "bin" || strings.HasPrefix(d.Name(), ".") && p != "../..") {
			return filepath.SkipDir
		}
		if strings.HasSuffix(p, ".go") {
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			if !regexp.MustCompile(`^// Copyright \d{4} Colin Meeks\n// SPDX-License-Identifier: Apache-2.0\n`).Match(data) {
				t.Errorf("%s: missing licence header; start the file with:\n%s", p, spdxHeader)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestLicenseFiles checks LICENSE, NOTICE and that THIRD_PARTY_LICENSES.md
// covers every module (at its current version) required by go.mod.
func TestLicenseFiles(t *testing.T) {
	read := func(name string) string {
		data, err := os.ReadFile("../../" + name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return string(data)
	}
	if lic := read("LICENSE"); !strings.Contains(lic, "Apache License\n                           Version 2.0, January 2004") {
		t.Error("LICENSE is not the Apache License 2.0")
	}
	if n := read("NOTICE"); !strings.Contains(n, "Copyright 2026 Colin Meeks") {
		t.Error("NOTICE lacks the copyright line")
	}
	third := read("THIRD_PARTY_LICENSES.md")
	req := regexp.MustCompile(`(?m)^\s*(?:require\s+)?([a-z0-9.\-]+\.[a-z]+/\S+)\s+(v\S+)\s*$`)
	mods := req.FindAllStringSubmatch(read("go.mod"), -1)
	if len(mods) == 0 {
		t.Fatal("no direct requirements found in go.mod")
	}
	for _, m := range mods {
		if !strings.Contains(third, "| "+m[2]+" |") || !strings.Contains(third, "\n## "+m[1]+"\n") {
			t.Errorf("THIRD_PARTY_LICENSES.md lacks %s %s: run `make licenses`", m[1], m[2])
		}
	}
}
