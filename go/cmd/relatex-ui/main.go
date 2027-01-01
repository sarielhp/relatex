// Command relatex-ui serves a local, accessible web guide for relatex on 127.0.0.1.
// It inspects the paper's current artifacts, prints every exact relatex command to
// the terminal as it executes, and streams live output to the browser.
package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

const tokenCookie = "relatex_ui_token"

type app struct {
	paperDir   string
	target     string
	outputDir  string
	relatexBin string
	token      string
	runner     *cmdRunner
	shutdown   chan struct{}

	accessibility bool
	allowUpload   bool
	a11yMu        sync.Mutex
	a11yPhase     string
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "relatex-ui:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("relatex-ui", flag.ContinueOnError)
	port := fs.Int("port", 0, "TCP port on 127.0.0.1 (0 picks a free port)")
	noOpen := fs.Bool("no-open", false, "Do not automatically open the browser")
	accessibility := fs.Bool("accessibility", false, "Open the accessibility review page and start preparing automatically: relatex-ui --accessibility paper.tex [--allow-upload]")
	allowUpload := fs.Bool("allow-upload", false, "Pass --allow-upload to relatex alt draft in the accessibility prepare chain (relatex-ui --accessibility paper.tex [--allow-upload])")
	relatexFlag := fs.String("relatex", "", "Path to relatex binary (default: sibling relatex or PATH)")
	var outputDir string
	fs.StringVar(&outputDir, "o", "", "Explicit output directory passed to relatex")
	fs.StringVar(&outputDir, "output", "", "Explicit output directory passed to relatex")
	positional, err := parseInterleaved(fs, args)
	if err != nil {
		return err
	}
	paperArg := "."
	if len(positional) > 1 {
		return fmt.Errorf("expected at most one paper path, got %d", len(positional))
	}
	if len(positional) == 1 {
		paperArg = positional[0]
	}
	paperDir, target, err := resolveTarget(paperArg)
	if err != nil {
		return err
	}
	if outputDir != "" {
		outputDir, err = filepath.Abs(outputDir)
		if err != nil {
			return err
		}
	}
	token, err := randomToken()
	if err != nil {
		return err
	}
	a := &app{
		paperDir:      paperDir,
		target:        target,
		outputDir:     outputDir,
		relatexBin:    resolveRelatexBin(*relatexFlag),
		token:         token,
		runner:        newCmdRunner(),
		shutdown:      make(chan struct{}),
		accessibility: *accessibility,
		allowUpload:   *allowUpload,
	}
	return a.serve(*port, *noOpen)
}

func (a *app) serve(port int, noOpen bool) error {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return err
	}
	addr := ln.Addr().String()
	url := fmt.Sprintf("http://%s/?token=%s", addr, a.token)
	if a.accessibility {
		url += "&next=a11y"
	}
	fmt.Printf("relatex-ui listening on %s\n", url)
	fmt.Printf("Paper: %s\n", a.target)
	fmt.Println("Every command triggered from the UI is printed below. Press Ctrl-C or click Quit to stop.")

	srv := &http.Server{
		Handler:           a.routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	errCh := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
		close(errCh)
	}()
	if a.accessibility {
		if err := a.beginA11yChain(context.Background(), a.prepareSteps(a.allowUpload), "preparing", "review"); err != nil {
			fmt.Printf("accessibility prepare not started: %v\n", err)
		}
	}
	if !noOpen {
		openBrowser(url)
	}
	select {
	case <-sigCh:
		fmt.Println("\nShutting down relatex-ui...")
	case <-a.shutdown:
		fmt.Println("Quit requested from UI; shutting down relatex-ui...")
	case err := <-errCh:
		return err
	}
	a.runner.cancel()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return srv.Shutdown(ctx)
}

// routes are the server's. A cookie is of a host whatever the port, so that the page of another local server would come with ours:
// a write from another origin is refused.
func (a *app) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", a.handleIndex)
	mux.HandleFunc("/guide", a.requireAuth(a.handleGuide))
	mux.HandleFunc("/api/state", a.requireAuth(a.handleState))
	mux.HandleFunc("/api/config", a.requireAuth(a.handleConfig))
	mux.HandleFunc("/api/run", a.requireAuth(a.handleRun))
	mux.HandleFunc("/api/cancel", a.requireAuth(a.handleCancel))
	mux.HandleFunc("/api/events", a.requireAuth(a.runner.handleEvents))
	mux.HandleFunc("/api/quit", a.requireAuth(a.handleQuit))
	mux.HandleFunc("/figs/", a.requireAuth(paperContent(a.handleFig)))
	mux.HandleFunc("/preview/", a.requireAuth(paperContent(a.handlePreview)))
	mux.HandleFunc("/a11y", a.requireAuth(a.handleA11yPage))
	mux.HandleFunc("/api/a11y/status", a.requireAuth(a.handleA11yStatus))
	mux.HandleFunc("/api/a11y/figures", a.requireAuth(a.handleA11yFigures))
	mux.HandleFunc("/api/a11y/priorities", a.requireAuth(a.handlePriorities))
	mux.HandleFunc("/api/a11y/prepare", a.requireAuth(a.handleA11yPrepare))
	mux.HandleFunc("/api/a11y/draft", a.requireAuth(a.handleA11yDraft))
	mux.HandleFunc("/api/a11y/save", a.requireAuth(a.handleA11ySave))
	mux.HandleFunc("/a11y/paper.pdf", a.requireAuth(a.handlePaperPDF))
	mux.HandleFunc("/a11y/tagged.pdf", a.requireAuth(a.handleTaggedPDF))
	return http.NewCrossOriginProtection().Handler(mux)
}

// paperContent serves what was made from the paper: on the origin of the page that runs commands, only relatex's own script files run.
func paperContent(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "script-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		next(w, r)
	}
}

func (a *app) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	if q := r.URL.Query().Get("token"); q != "" && a.validToken(q) {
		http.SetCookie(w, &http.Cookie{
			Name:     tokenCookie,
			Value:    a.token,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteStrictMode,
		})
		dest := "/"
		if r.URL.Query().Get("next") == "a11y" {
			dest = "/a11y"
		}
		http.Redirect(w, r, dest, http.StatusSeeOther)
		return
	}
	if !a.authorized(r) {
		http.Error(w, "Forbidden: open the tokenized URL printed by relatex-ui.", http.StatusForbidden)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(indexHTML))
}

func (a *app) handleGuide(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(guideHTML))
}

func (a *app) handleState(w http.ResponseWriter, _ *http.Request) {
	st := a.inspectState()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	encodeJSON(w, st)
}

func (a *app) handleRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	var req runRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}
	args, err := a.buildArgs(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	cmdStr, err := a.runner.start(context.WithoutCancel(r.Context()), a.paperDir, a.relatexBin, args)
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	encodeJSON(w, map[string]any{"started": true, "command": cmdStr})
}

func (a *app) handleCancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	a.runner.cancel()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write([]byte(`{"canceled":true}`))
}

func (a *app) handleQuit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write([]byte(`{"quitting":true}`))
	select {
	case <-a.shutdown:
	default:
		close(a.shutdown)
	}
}

func (a *app) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.authorized(r) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

func (a *app) authorized(r *http.Request) bool {
	if c, err := r.Cookie(tokenCookie); err == nil && a.validToken(c.Value) {
		return true
	}
	if a.validToken(r.Header.Get("X-Relatex-Token")) {
		return true
	}
	return a.validToken(r.URL.Query().Get("token"))
}

func (a *app) validToken(got string) bool {
	return len(got) == len(a.token) && subtle.ConstantTimeCompare([]byte(got), []byte(a.token)) == 1
}

func randomToken() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func resolveTarget(arg string) (paperDir, target string, err error) {
	abs, err := filepath.Abs(arg)
	if err != nil {
		return "", "", err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return "", "", err
	}
	if info.IsDir() {
		return abs, abs, nil
	}
	if !strings.EqualFold(filepath.Ext(abs), ".tex") {
		return "", "", fmt.Errorf("expected a directory or .tex file, got %s", arg)
	}
	return filepath.Dir(abs), abs, nil
}

func resolveRelatexBin(flagVal string) string {
	if flagVal != "" {
		return flagVal
	}
	if exe, err := os.Executable(); err == nil {
		sibling := filepath.Join(filepath.Dir(exe), "relatex")
		if runtime.GOOS == "windows" {
			sibling += ".exe"
		}
		if info, err := os.Stat(sibling); err == nil && !info.IsDir() {
			return sibling
		}
	}
	return "relatex"
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		opener := "xdg-open"
		if browser := os.Getenv("BROWSER"); browser != "" {
			opener = browser
		}
		cmd = exec.Command(opener, url)
	}
	_ = cmd.Start()
}

// parseInterleaved parses flags given before or after the positional arguments
// (relatex-ui paper.tex --accessibility), which flag.Parse alone stops at; "--" ends the flags.
func parseInterleaved(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rest := fs.Args()
		if len(rest) == 0 {
			return positional, nil
		}
		if len(args) > len(rest) && args[len(args)-len(rest)-1] == "--" {
			return append(positional, rest...), nil
		}
		positional = append(positional, rest[0])
		args = rest[1:]
	}
}
