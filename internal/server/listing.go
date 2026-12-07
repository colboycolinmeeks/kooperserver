// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/colboycolinmeeks/kooperserver/internal/version"
)

// Entry is one file or folder in a listing.
type Entry struct {
	Name    string
	IsDir   bool
	Size    int64
	ModTime time.Time
	Link    bool // a symlink; the other fields describe its target
	Broken  bool // a symlink whose target is missing, or can't be reached
}

// ListDir lists the folder dir of fsys: folders first, then files, each
// sorted by name ignoring case. Symlinks are described by their target.
func ListDir(fsys fs.FS, dir string, showHidden bool) ([]Entry, error) {
	des, err := fs.ReadDir(fsys, dir)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(des))
	for _, de := range des {
		n := de.Name()
		if !showHidden && IsHidden(n) {
			continue
		}
		e := Entry{Name: n, Link: de.Type()&fs.ModeSymlink != 0}
		info, err := fs.Stat(fsys, path.Join(dir, n)) // follows symlinks
		if err != nil {
			if info, err = de.Info(); err != nil {
				continue // removed since ReadDir
			}
			e.Broken = true
		}
		e.IsDir = info.IsDir()
		e.Size = info.Size()
		e.ModTime = info.ModTime()
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.IsDir != b.IsDir {
			return a.IsDir
		}
		if la, lb := strings.ToLower(a.Name), strings.ToLower(b.Name); la != lb {
			return la < lb
		}
		return a.Name < b.Name
	})
	return out, nil
}

// HumanSize formats a byte count: "512 B", "1.2 KB", "3.4 MB".
func HumanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for q := n / unit; q >= unit; q /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

type listItem struct {
	Name, Href, Size, Modified string
	IsDir                      bool
}

type listPage struct {
	Reload  template.HTML // the live-reload script tag, if on
	Version string        // e.g. 1.0.0, shown in the header
	Path    string
	Parent  bool
	Items   []listItem
	Missing string // the index files looked for
}

func (s *Server) list(w http.ResponseWriter, r *http.Request, fsys fs.FS, name, urlPath string) {
	entries, err := ListDir(fsys, name, s.ShowHidden())
	if err != nil {
		http.Error(w, "500 the folder can't be read", http.StatusInternalServerError)
		return
	}
	page := listPage{Reload: s.reloadTag(), Version: version.Version, Path: urlPath, Parent: name != ".", Missing: strings.Join(IndexFiles, " or ")}
	for _, e := range entries {
		if e.Broken {
			continue // a broken link, or one leading out of the folder: it can't be served
		}
		// "./" stops a name such as "a:b" being read as a URL scheme.
		it := listItem{Name: e.Name, Href: "./" + url.PathEscape(e.Name), IsDir: e.IsDir,
			Modified: e.ModTime.Format("2006-01-02 15:04")}
		if e.IsDir {
			it.Name += "/"
			it.Href += "/"
		} else {
			it.Size = HumanSize(e.Size)
		}
		page.Items = append(page.Items, it)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Robots-Tag", ownPageRobots)
	if r.Method == http.MethodHead {
		return
	}
	listTemplate.Execute(w, page)
}

// The listing uses the same colours as the blue theme of the UI.
var listTemplate = template.Must(template.New("list").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="robots" content="noindex, nofollow">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Path}} · ks</title>
<style>
  :root { color-scheme: dark; }
  body { margin: 0; background: #0000ff; color: #fff;
         font: 15px/1.6 ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; }
  header, footer { background: #008787; color: #000; padding: .3em 1em; }
  header b { margin-right: 1em; }
  header .ver { float: right; }
  main { padding: .5em 1em 1.5em; }
  p { color: #bcbcbc; margin: .5em 0 1em; }
  table { border-collapse: collapse; width: 100%; max-width: 60em; }
  th { color: #ffff5f; text-align: left; font-weight: bold; padding: 0 1.5em 0 .5em; }
  td { padding: 0 1.5em 0 .5em; white-space: nowrap; }
  td.size { text-align: right; }
  td.when { color: #bcbcbc; }
  a { color: #fff; text-decoration: none; display: block; }
  a.dir { color: #ffff5f; font-weight: bold; }
  tr:hover td, a:focus { background: #008700; outline: none; }
</style>
</head>
<body>
<header><b>ks</b>{{.Path}}<span class="ver">Kooper Server {{.Version}}</span></header>
<main>
<p>This folder has no {{.Missing}}, so here are its files. Choose one to open it.</p>
<table>
<thead><tr><th>Name</th><th>Size</th><th>Modified</th></tr></thead>
<tbody>
{{- if .Parent}}
<tr><td><a class="dir" href="../">../</a></td><td></td><td></td></tr>
{{- end}}
{{- range .Items}}
<tr><td><a{{if .IsDir}} class="dir"{{end}} href="{{.Href}}">{{.Name}}</a></td><td class="size">{{.Size}}</td><td class="when">{{.Modified}}</td></tr>
{{- end}}
</tbody>
</table>
{{- if not .Items}}
<p>The folder is empty.</p>
{{- end}}
</main>
{{.Reload}}
</body>
</html>
`))

// idlePage is the data for idleTemplate.
type idlePage struct {
	Reload  template.HTML // the live-reload script tag, if on
	Version string        // e.g. 1.0.0
	Release string        // e.g. 1.0.0 "First Release"
}

var idleTemplate = template.Must(template.New("idle").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="robots" content="noindex, nofollow">
<title>Nothing served · ks</title>
<style>
  body { margin: 0; background: #0000ff; color: #fff;
         font: 15px/1.6 ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; }
  header { background: #008787; color: #000; padding: .3em 1em; }
  header .ver { float: right; }
  main { padding: 1em; }
  .dim { color: #bcbcbc; }
</style>
</head>
<body>
<header><b>ks</b><span class="ver">Kooper Server {{.Version}}</span></header>
<main>
<p>Nothing is being served yet.</p>
<p>In ks, find the folder you want and press <b>s</b> to serve it, or choose a file to open it.{{if not .Reload}} Then reload this page.{{end}}</p>
<p class="dim">Kooper Server {{.Release}}. Press <b>w</b> in ks to see what's new, or <b>?</b> for help.</p>
</main>
{{.Reload}}
</body>
</html>
`))
