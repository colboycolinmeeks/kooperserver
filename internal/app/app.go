// Copyright 2026 Colin Meeks
// SPDX-License-Identifier: Apache-2.0

// Package app is the ks command: its flags, the --serve mode without a UI,
// and starting the server and the UI.
package app

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/colboycolinmeeks/kooperserver/internal/desktop"
	"github.com/colboycolinmeeks/kooperserver/internal/server"
	"github.com/colboycolinmeeks/kooperserver/internal/textutil"
	"github.com/colboycolinmeeks/kooperserver/internal/ui"
	"github.com/colboycolinmeeks/kooperserver/internal/version"
)

// Exit codes.
const (
	exitOK    = 0
	exitError = 1 // the folder can't be served, or the run failed
	exitUsage = 2 // bad flags or arguments
)

const defaultPort = 8080

// Run is the whole program apart from the process exit, so tests can call
// it with their own arguments and output. It returns the exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	// Used by the Makefile, so not listed in the help.
	if len(args) > 0 {
		switch args[0] {
		case "--release-notes", "-release-notes": // ks --release-notes [VERSION]
			v := ""
			if len(args) > 1 {
				v = args[1]
			}
			notes, err := version.ReleaseNotesMarkdown(v)
			if err != nil {
				fmt.Fprintln(stderr, "ks:", err)
				return exitError
			}
			fmt.Fprint(stdout, notes)
			return exitOK
		case "--changelog", "-changelog":
			fmt.Fprint(stdout, version.ChangelogMarkdown())
			return exitOK
		}
	}

	fs, o := newFlagSet(stderr)
	host, port, noOpen, serveOnly, showHidden := o.host, o.port, o.noOpen, o.serveOnly, o.showHidden
	showVersion, showHelp, themeName := o.showVersion, o.showHelp, o.themeName

	positional, err := parseInterspersed(fs, args)
	if err != nil {
		fmt.Fprintln(stderr, "Run 'ks --help' for usage.")
		return exitUsage // the flag package has already printed the error
	}

	fail := func(code int, err error) int {
		fmt.Fprintln(stderr, "ks:", err)
		return code
	}

	if *showHelp {
		printHelp(stdout)
		return exitOK
	}
	if *showVersion {
		fmt.Fprintln(stdout, strings.Join(version.Report(false), "\n"))
		return exitOK
	}
	if len(positional) > 1 {
		return fail(exitUsage, fmt.Errorf("give one folder or file, not %d (run 'ks --help' for usage)", len(positional)))
	}
	if *port < 0 || *port > 65535 {
		return fail(exitUsage, fmt.Errorf("--port must be between 0 and 65535, not %d", *port))
	}
	portGiven := false
	fs.Visit(func(f *flag.Flag) { portGiven = portGiven || f.Name == "port" || f.Name == "p" })
	theme, err := ui.LookupTheme(*themeName)
	if err != nil {
		return fail(exitUsage, err)
	}

	// Where to start browsing, and what to serve and open first. Naming a
	// folder or file asks for it to be served; with no argument nothing is
	// served until the user picks something (except with -s, which only
	// serves).
	target := "."
	if len(positional) == 1 {
		target = positional[0]
	}
	top, startFile, err := resolveTarget(target)
	if err != nil {
		return fail(exitError, err)
	}
	root := ""
	if len(positional) == 1 || *serveOnly {
		root = top
	}

	srv := server.New(root, *showHidden)
	srv.AllowHosts = splitList(o.allowHosts)
	srv.FollowLinks = *o.followLinks
	srv.AllowCrossSite = *o.allowCrossSite
	srv.Proxies = *o.proxies
	srv.SPA = *o.spa
	if !*o.noReload {
		srv.Reload = server.NewReloader()
	}
	ln, err := server.Listen(*host, *port, !portGiven)
	if err != nil {
		return fail(exitError, err)
	}
	base := server.BaseURL(ln.Addr())
	startURL := ""
	if root != "" {
		startURL = base + "/"
	}
	if startFile != "" {
		startURL = server.SiteURL(base, root, startFile, false)
	}
	httpSrv := &http.Server{Handler: srv, ReadHeaderTimeout: 10 * time.Second}
	defer func() {
		srv.Close() // end the live-reload streams, or Shutdown waits for them
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		httpSrv.Shutdown(ctx)
	}()
	// On every interface, say where other machines can find the site.
	note, netBase := "", ""
	if server.AllInterfaces(*host) {
		note = "listening on all interfaces"
		_, port, _ := net.SplitHostPort(ln.Addr().String())
		if addrs, err := net.InterfaceAddrs(); err == nil {
			if u := server.NetworkURL(addrs, port); u != "" {
				note = "on your network: " + u
				netBase = strings.TrimSuffix(u, "/")
			}
		}
	}

	if *serveOnly {
		var mu sync.Mutex // requests are logged from many goroutines
		srv.OnRequest = func(l server.RequestLog) {
			mu.Lock()
			fmt.Fprintln(stdout, textutil.Clean(l.String()))
			mu.Unlock()
		}
		if rl := srv.Reload; rl != nil {
			last := 0
			rl.OnPages = func() {
				mu.Lock()
				defer mu.Unlock()
				if n := rl.Pages(); n != last {
					last = n
					fmt.Fprintf(stdout, "%s live reload: %s\n", time.Now().Format("15:04:05"), ui.PagesText(n))
				}
			}
			rl.OnChange = func(paths []string) {
				mu.Lock()
				defer mu.Unlock()
				fmt.Fprintf(stdout, "%s changed: %s\n", time.Now().Format("15:04:05"), textutil.Clean(strings.Join(paths, " ")))
			}
		}
		go httpSrv.Serve(ln)
		fmt.Fprintf(stdout, "ks: serving %s at %s", textutil.Clean(root), base+"/")
		if note != "" {
			fmt.Fprint(stdout, " ("+note+")")
		}
		fmt.Fprintln(stdout, " · ctrl+c stops")
		for _, p := range srv.Proxies {
			fmt.Fprintln(stdout, "ks: proxying", textutil.Clean(p.String()))
		}
		home, _ := os.UserHomeDir()
		if server.BroadFolder(root, home) {
			fmt.Fprintf(stderr, "ks: warning: %s is your home folder, a folder above it or the top of a disk;"+
				" everything in it but hidden files can be read\n", textutil.Clean(root))
		}
		if !*noOpen {
			if err := desktop.OpenBrowser(startURL); err != nil {
				fmt.Fprintln(stderr, "ks: could not open the browser:", err)
			}
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		<-ctx.Done()
		return exitOK
	}

	m := ui.New(ui.Config{
		Server:     srv,
		Base:       base,
		Dir:        top,
		Theme:      theme,
		ListenNote: note,
		NetBase:    netBase,
		AutoOpen:   !*noOpen,
		StartFile:  startFile,
		StartURL:   startURL,
	})
	p := tea.NewProgram(m, tea.WithAltScreen())
	// Send blocks until the UI takes the message, so it runs on its own and
	// a request never waits on the UI. Set before Serve starts, so it is
	// never read and written at once.
	srv.OnRequest = func(l server.RequestLog) { go p.Send(ui.RequestMsg(l)) }
	if srv.Reload != nil {
		srv.Reload.OnPages = func() { go p.Send(ui.PagesMsg{}) }
		srv.Reload.OnChange = func(paths []string) { go p.Send(ui.ChangeMsg(paths)) }
	}
	go httpSrv.Serve(ln)
	if _, err := p.Run(); err != nil {
		return fail(exitError, err)
	}
	return exitOK
}

// proxyList collects --proxy, which can be given more than once.
type proxyList []server.Proxy

func (l *proxyList) String() string {
	var s []string
	for _, p := range *l {
		s = append(s, p.String())
	}
	return strings.Join(s, ", ")
}

func (l *proxyList) Set(v string) error {
	p, err := server.ParseProxy(v)
	if err != nil {
		return err
	}
	*l = append(*l, p)
	return nil
}

// splitList splits a comma-separated option into its items.
func splitList(v *string) []string {
	var out []string
	for _, f := range strings.Split(*v, ",") {
		if f = strings.TrimSpace(f); f != "" {
			out = append(out, f)
		}
	}
	return out
}

// options are where the flags' values go.
type options struct {
	host, themeName, allowHosts                                                      *string
	port                                                                             *int
	noOpen, serveOnly, showHidden, followLinks, noReload, spa, showVersion, showHelp *bool
	allowCrossSite                                                                   *bool
	proxies                                                                          *proxyList
}

// newFlagSet defines ks's flags. Every one must be documented in helpText;
// TestHelpDocumentsEveryFlag checks.
func newFlagSet(stderr io.Writer) (*flag.FlagSet, options) {
	fs := flag.NewFlagSet("ks", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {} // --help prints the full help; errors get a hint
	o := options{
		host:           fs.String("host", envOr("KS_HOST", "127.0.0.1"), "address to listen on"),
		allowHosts:     fs.String("allow-host", envOr("KS_ALLOW_HOST", ""), "more host names to answer to"),
		port:           fs.Int("port", defaultPort, "port to listen on"),
		noOpen:         fs.Bool("no-open", false, "don't open the browser"),
		serveOnly:      fs.Bool("serve", false, "serve without the interactive UI"),
		showHidden:     fs.Bool("all", false, "show and serve hidden files"),
		followLinks:    fs.Bool("follow-links", false, "serve through symlinks that lead out of the folder"),
		allowCrossSite: fs.Bool("allow-cross-site", false, "let pages on other sites load files from ks"),
		proxies:        &proxyList{},
		noReload:       fs.Bool("no-reload", false, "turn off live reload"),
		spa:            fs.Bool("spa", false, "serve the top index page for page URLs that don't exist"),
		showVersion:    fs.Bool("version", false, "print the version, release and build information and exit"),
		showHelp:       fs.Bool("help", false, "show the help and exit"),
		themeName:      fs.String("theme", envOr("KS_THEME", ui.DefaultTheme), "colour theme"),
	}
	fs.Var(o.proxies, "proxy", "send requests under PATH to another server: PATH=URL")
	// Short names. The flag package accepts -x and --x alike.
	fs.IntVar(o.port, "p", defaultPort, "short for --port")
	fs.BoolVar(o.noOpen, "n", false, "short for --no-open")
	fs.BoolVar(o.serveOnly, "s", false, "short for --serve")
	fs.BoolVar(o.showHidden, "a", false, "short for --all")
	fs.BoolVar(o.showVersion, "v", false, "short for --version")
	fs.BoolVar(o.showHelp, "h", false, "short for --help")
	return fs, o
}

// parseInterspersed parses args with fs, allowing options after the
// folder as well as before it, and returns the other arguments. After
// "--", everything is an argument, even if it starts with '-'.
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rest := fs.Args()
		if used := len(args) - len(rest); used > 0 && args[used-1] == "--" {
			return append(positional, rest...), nil
		}
		if len(rest) == 0 {
			return positional, nil
		}
		positional = append(positional, rest[0])
		args = rest[1:]
	}
}

// resolveTarget turns the command-line argument into the folder to serve
// and, if the argument is a file, that file.
func resolveTarget(target string) (root, file string, err error) {
	abs, err := filepath.Abs(target)
	if err != nil {
		return "", "", err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", "", err
	}
	if info.IsDir() {
		return abs, "", nil
	}
	if !info.Mode().IsRegular() {
		return "", "", fmt.Errorf("%s is not a file or folder", abs)
	}
	return filepath.Dir(abs), abs, nil
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
