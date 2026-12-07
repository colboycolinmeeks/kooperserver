// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"html/template"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
)

// A file other than a page, opened in a tab by itself (a stylesheet, a
// text file, an image), has nowhere to put the script. So when the browser
// opens one in a tab, ks sends a viewer page instead: the file fills it in
// a frame, whose own request gets the file exactly as it is on disk, and
// the viewer carries the script. Requests that aren't the browser opening
// a tab (a page loading the file, curl) get the file as before.

// openedInTab reports whether r is the browser opening a document in a
// tab or window, rather than a page loading something it uses.
func openedInTab(r *http.Request) bool {
	return r.Method == http.MethodGet && r.Header.Get("Sec-Fetch-Dest") == "document"
}

// contentType is the type the file name of fsys is sent as: by its
// extension, else by its first bytes, as http.ServeContent decides.
func contentType(fsys fs.FS, name string) string {
	if t := mime.TypeByExtension(path.Ext(name)); t != "" {
		return t
	}
	f, err := fsys.Open(name)
	if err != nil {
		return ""
	}
	defer f.Close()
	buf := make([]byte, 512)
	n, _ := io.ReadFull(f, buf)
	return http.DetectContentType(buf[:n])
}

// shownInline reports whether browsers show a file of type ctype in the
// tab, rather than downloading it. Only those get the viewer: in a frame,
// a download would start again on every save.
func shownInline(ctype string) bool {
	t, _, err := mime.ParseMediaType(ctype)
	if err != nil {
		return false
	}
	major, sub, _ := strings.Cut(t, "/")
	switch {
	case major == "text", major == "image", major == "audio", major == "video":
		return true
	case major != "application":
		return false
	}
	switch sub {
	case "json", "xml", "pdf", "javascript", "xhtml+xml":
		return true
	}
	return strings.HasSuffix(sub, "+json") || strings.HasSuffix(sub, "+xml")
}

// sendViewer sends the viewer page for the file name, of type ctype, which
// r asked for.
func sendViewer(w http.ResponseWriter, r *http.Request, name, ctype string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Robots-Tag", ownPageRobots)
	viewerTemplate.Execute(w, viewerPage{Name: path.Base(name), Src: r.URL.RequestURI(),
		Image: strings.HasPrefix(ctype, "image/"), Reload: reloadTag})
}

// viewerPage is the data for viewerTemplate.
type viewerPage struct {
	Name   string        // the file's name, for the tab
	Src    string        // its URL
	Image  bool          // shown as an image rather than in a frame
	Reload template.HTML // the live-reload script tag
}

// The viewer page. A change reloads only the file (window.__ksReload, which
// the live-reload script calls instead of reloading the page): a frame
// keeps its scroll position, and an image is fetched again. An image is
// shown the way browsers show one opened by itself: centred on a dark
// background and shrunk to fit, with a click to see it at full size when
// it is bigger than the window.
var viewerTemplate = template.Must(template.New("viewer").Parse(`<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<meta name="robots" content="noindex, nofollow">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Name}}</title>
<style>
  html, body { margin: 0; height: 100%; }
  iframe { display: block; border: 0; width: 100%; height: 100%; }
  body.image { display: flex; background: #0e0e0e; }
  body.image img { margin: auto; }
  body.image img.fit { max-width: 100vw; max-height: 100vh; }
</style>
</head>
{{- if .Image}}
<body class="image"><img class="fit" src="{{.Src}}" alt="{{.Name}}">
<script>
  const img = document.querySelector("img");
  const big = () => img.naturalWidth > innerWidth || img.naturalHeight > innerHeight;
  const cursor = () => {
    img.style.cursor = !big() ? "" : img.classList.contains("fit") ? "zoom-in" : "zoom-out";
  };
  img.addEventListener("load", cursor);
  addEventListener("resize", cursor);
  img.addEventListener("click", () => {
    if (big() || !img.classList.contains("fit")) img.classList.toggle("fit");
    cursor();
  });
  window.__ksReload = () => {
    const url = new URL(img.src);
    url.searchParams.set("ks", Date.now());
    img.src = url.href;
  };
</script>
{{- else}}
<body><iframe src="{{.Src}}" title="{{.Name}}"></iframe>
<script>
  window.__ksReload = () => {
    const frame = document.querySelector("iframe");
    const win = frame.contentWindow;
    const x = win.scrollX, y = win.scrollY;
    frame.addEventListener("load", () => frame.contentWindow.scrollTo(x, y), { once: true });
    win.location.reload();
  };
</script>
{{- end}}
{{.Reload}}
</body>
</html>
`))
