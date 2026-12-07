// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Within reports whether p is dir or inside it.
func Within(dir, p string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// BroadFolder reports whether serving dir would serve far more than a
// site: the home folder, a folder above it, or the top of a filesystem.
func BroadFolder(dir, home string) bool {
	return filepath.Dir(dir) == dir || (home != "" && Within(dir, home))
}

// BehindLink reports whether p is inside root by its path, but the server
// serving root wouldn't reach it, because the way there goes through a
// symlink that leads out of root (and FollowLinks is off). It looks p up
// exactly as the server does (see siteFS), so the two can't disagree.
func (s *Server) BehindLink(root, p string) bool {
	if root == "" || !Within(root, p) {
		return false
	}
	if _, err := os.Stat(p); err != nil {
		return false // missing or broken: not a question of links
	}
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return false
	}
	fsys, done, err := s.siteFS(root)
	if err != nil {
		return false
	}
	defer done()
	_, err = fs.Stat(fsys, filepath.ToSlash(rel))
	return err != nil
}
