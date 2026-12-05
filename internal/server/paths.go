// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"path/filepath"
	"strings"
)

// within reports whether p is dir or inside it.
func Within(dir, p string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// broadFolder reports whether serving dir would serve far more than a
// site: the home folder, a folder above it, or the top of a filesystem.
func BroadFolder(dir, home string) bool {
	return filepath.Dir(dir) == dir || (home != "" && Within(dir, home))
}

// linksOutside reports whether p, inside root, can only be reached from
// root through a symlink that leads out of it. Without --follow-links the
// server won't follow such a link, so p isn't served.
func LinksOutside(root, p string) bool {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	realP, err := filepath.EvalSymlinks(p)
	if err != nil {
		return false // missing or broken: not a question of links
	}
	return !Within(realRoot, realP)
}
