package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"slices"
	"strings"
	"sync"
)

type runRequest struct {
	Action        string   `json:"action"`
	Key           string   `json:"key"`
	Alt           string   `json:"alt"`
	Long          string   `json:"long"`
	Details       string   `json:"details"`
	AllowUpload   bool     `json:"allow_upload"`
	Redraft       bool     `json:"redraft"`
	Formats       []string `json:"formats"`
	Split         string   `json:"split"`
	Synctex       string   `json:"synctex"`
	NoSourceFonts bool     `json:"no_source_fonts"`
	NoCache       bool     `json:"no_cache"`
	Hermetic      bool     `json:"hermetic"`
	Output        string   `json:"output"`
	TargetScope   string   `json:"target_scope"`
}

type sseEvent struct {
	Kind string
	Data string
}

// chainStep is one command of a chain run by startChain; a Soft step's failure is recorded but does not stop the chain.
type chainStep struct {
	Name string
	Args []string
	Soft bool
}

// stepOutcome is the recorded result of one chain step, kept capped at the last 200 output lines.
type stepOutcome struct {
	Name    string   `json:"name"`
	Command string   `json:"command"`
	OK      bool     `json:"ok"`
	Soft    bool     `json:"soft"`
	Error   string   `json:"error,omitempty"`
	Lines   []string `json:"lines"`
}

type cmdRunner struct {
	mu          sync.Mutex
	running     bool
	activeCmd   string
	cancelFn    context.CancelFunc
	subscribers map[chan sseEvent]struct{}
	chain       []stepOutcome
	chainIdx    int
	chainActive bool
}

func newCmdRunner() *cmdRunner {
	return &cmdRunner{subscribers: map[chan sseEvent]struct{}{}}
}

func (r *cmdRunner) status() (bool, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running, r.activeCmd
}

func (r *cmdRunner) cancel() {
	r.mu.Lock()
	fn := r.cancelFn
	r.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func (r *cmdRunner) broadcast(kind string, payload any) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return
	}
	ev := sseEvent{Kind: kind, Data: string(raw)}
	r.mu.Lock()
	defer r.mu.Unlock()
	for ch := range r.subscribers {
		select {
		case ch <- ev:
		default:
		}
	}
}

func (r *cmdRunner) reserve(parent context.Context, command string) (context.Context, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.running {
		return nil, errors.New("a command is already running; wait or cancel it first")
	}
	ctx, cancel := context.WithCancel(parent)
	r.running = true
	r.activeCmd = command
	r.cancelFn = cancel
	return ctx, nil
}

func (r *cmdRunner) release() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cancelFn()
	r.running = false
	r.activeCmd = ""
	r.cancelFn = nil
}

func (r *cmdRunner) start(parent context.Context, dir, bin string, args []string) (string, error) {
	cmdStr := formatCommand(bin, args)
	ctx, err := r.reserve(parent, cmdStr)
	if err != nil {
		return "", err
	}
	fmt.Printf("$ %s\n", cmdStr)
	r.broadcast("start", map[string]any{"command": cmdStr})

	go r.execAndStream(ctx, dir, bin, args)
	return cmdStr, nil
}

func (r *cmdRunner) execAndStream(ctx context.Context, dir, bin string, args []string) {
	defer r.release()
	_, err := r.execOne(ctx, dir, bin, args)
	code := exitCode(err)
	fmt.Printf("[done: exit %d]\n", code)
	r.broadcast("done", map[string]any{"exit_code": code, "ok": code == 0})
}

// longestLine is how much of a line of output, in bytes, is shown as one.
const longestLine = 64 * 1024

// execOne runs one command synchronously, printing and streaming its output like start does, and
// returns the last 200 output lines and its error. The caller prints "$ cmd" and the [done] line.
func (r *cmdRunner) execOne(ctx context.Context, dir, bin string, args []string) ([]string, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	pr, pw := io.Pipe()
	cmd.Stdout = pw
	cmd.Stderr = pw
	if err := cmd.Start(); err != nil {
		_ = pw.Close()
		_ = pr.Close()
		msg := "failed to start command: " + err.Error()
		fmt.Println(msg)
		r.broadcast("line", map[string]any{"text": msg})
		return []string{msg}, err
	}
	var lines []string
	doneReading := make(chan struct{})
	go func() {
		defer close(doneReading)
		// A line longer than the buffer comes in pieces: the pipe is read to its end, or the command would wait at it for ever.
		output := bufio.NewReaderSize(pr, longestLine)
		for {
			piece, _, err := output.ReadLine()
			if err != nil {
				return
			}
			line := string(piece)
			fmt.Println("  " + line)
			r.broadcast("line", map[string]any{"text": line})
			lines = appendCappedLine(lines, line)
		}
	}()
	err := cmd.Wait()
	_ = pw.Close()
	<-doneReading
	_ = pr.Close()
	return lines, err
}

func appendCappedLine(lines []string, line string) []string {
	if len(lines) >= 200 {
		copy(lines, lines[1:])
		lines[len(lines)-1] = line
		return lines
	}
	return append(lines, line)
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return exitErr.ExitCode()
	}
	return 1
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// startChain runs steps one after another in one goroutine and calls done once at the end (ok = no
// hard failure and not canceled). It refuses while anything is already running.
func (r *cmdRunner) startChain(parent context.Context, dir, bin string, steps []chainStep, done func(ok bool)) error {
	if len(steps) == 0 {
		return errors.New("no steps to run")
	}
	r.mu.Lock()
	if r.running {
		r.mu.Unlock()
		return errors.New("a command is already running; wait or cancel it first")
	}
	ctx, cancel := context.WithCancel(parent)
	r.running = true
	r.activeCmd = formatCommand(bin, steps[0].Args)
	r.cancelFn = cancel
	r.chain = chainOutcomes(bin, steps)
	r.chainIdx = 0
	r.chainActive = true
	r.mu.Unlock()
	go func() {
		ok := r.runChain(ctx, dir, bin, steps)
		cancel()
		r.mu.Lock()
		r.running = false
		r.activeCmd = ""
		r.cancelFn = nil
		r.chainActive = false
		r.mu.Unlock()
		if done != nil {
			done(ok)
		}
	}()
	return nil
}

func chainOutcomes(bin string, steps []chainStep) []stepOutcome {
	outcomes := make([]stepOutcome, len(steps))
	for i, step := range steps {
		outcomes[i] = stepOutcome{Name: step.Name, Command: formatCommand(bin, step.Args), Soft: step.Soft, Lines: []string{}}
	}
	return outcomes
}

func (r *cmdRunner) runChain(ctx context.Context, dir, bin string, steps []chainStep) bool {
	for i, step := range steps {
		if ctx.Err() != nil {
			return false
		}
		if !r.runChainStep(ctx, dir, bin, i, step) {
			return false
		}
	}
	return ctx.Err() == nil
}

// runChainStep runs one step, records its outcome, and reports whether the chain goes on.
func (r *cmdRunner) runChainStep(ctx context.Context, dir, bin string, index int, step chainStep) bool {
	cmdStr := formatCommand(bin, step.Args)
	r.mu.Lock()
	r.activeCmd = cmdStr
	r.chainIdx = index
	r.mu.Unlock()
	fmt.Printf("$ %s\n", cmdStr)
	r.broadcast("start", map[string]any{"command": cmdStr, "step": step.Name})
	lines, err := r.execOne(ctx, dir, bin, step.Args)
	fmt.Printf("[done: exit %d]\n", exitCode(err))
	r.recordStep(index, step, cmdStr, err, lines)
	r.broadcast("step_done", map[string]any{"step": step.Name, "ok": err == nil, "error": errorText(err)})
	if err == nil {
		return ctx.Err() == nil
	}
	return step.Soft && ctx.Err() == nil
}

func (r *cmdRunner) recordStep(index int, step chainStep, cmdStr string, err error, lines []string) {
	if lines == nil {
		lines = []string{}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if index < len(r.chain) {
		r.chain[index] = stepOutcome{Name: step.Name, Command: cmdStr, OK: err == nil, Soft: step.Soft, Error: errorText(err), Lines: lines}
	}
}

// chainSnapshot returns a copy of the last chain's step outcomes and the current step name, "" when idle.
func (r *cmdRunner) chainSnapshot() ([]stepOutcome, string) {
	if r == nil {
		return nil, ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	outcomes := make([]stepOutcome, len(r.chain))
	for i, outcome := range r.chain {
		lines := make([]string, len(outcome.Lines))
		copy(lines, outcome.Lines)
		outcome.Lines = lines
		outcomes[i] = outcome
	}
	current := ""
	if r.chainActive && r.running && r.chainIdx < len(r.chain) {
		current = r.chain[r.chainIdx].Name
	}
	return outcomes, current
}

func (r *cmdRunner) handleEvents(w http.ResponseWriter, req *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch := make(chan sseEvent, 128)
	r.mu.Lock()
	r.subscribers[ch] = struct{}{}
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		delete(r.subscribers, ch)
		r.mu.Unlock()
	}()

	_, _ = fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()
	for {
		select {
		case <-req.Context().Done():
			return
		case ev := <-ch:
			_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Kind, ev.Data)
			flusher.Flush()
		}
	}
}

func (a *app) buildArgs(req runRequest) ([]string, error) {
	switch req.Action {
	case "build_fast":
		return a.appendOutput([]string{a.target, "--html", "--epub", "--pdf-ua"}, req.Output), nil
	case "lint":
		return []string{"lint", "--accessibility", a.target}, nil
	case "alt_draft":
		args := []string{"alt", "draft", a.paperDir}
		if req.AllowUpload {
			args = append(args, "--allow-upload")
		}
		if req.Redraft {
			args = append(args, "--redraft")
		}
		return args, nil
	case "alt_set":
		return a.buildAltSetArgs(req)
	case "alt_accept":
		if err := validateFigureKey(req.Key); err != nil {
			return nil, err
		}
		return a.reviewProductArgs([]string{"alt", "accept", req.Key, a.paperDir}), nil
	case "alt_accept_all":
		return a.reviewProductArgs([]string{"alt", "accept", "--all", a.paperDir}), nil
	case "alt_review":
		return a.reviewProductArgs([]string{"alt", "review", a.paperDir}), nil
	case "certify":
		return a.appendOutput([]string{a.target, "--accessible"}, req.Output), nil
	case "convert":
		return a.buildConvertArgs(req)
	case "doctor":
		if req.TargetScope == "paper" {
			return []string{"doctor", a.target}, nil
		}
		return []string{"doctor"}, nil
	case "capabilities":
		return []string{"capabilities"}, nil
	case "inspect":
		return []string{"inspect", a.target}, nil
	case "config":
		return []string{"config", a.paperDir}, nil
	case "config_init":
		return []string{"config", "--init"}, nil
	case "config_init_project":
		return []string{"config", a.paperDir, "--init-project"}, nil
	case "bib_clean":
		return []string{"bib-clean", a.target}, nil
	default:
		return nil, fmt.Errorf("unknown action: %q", req.Action)
	}
}

func (a *app) buildAltSetArgs(req runRequest) ([]string, error) {
	if err := validateFigureKey(req.Key); err != nil {
		return nil, err
	}
	if strings.TrimSpace(req.Alt) == "" && strings.TrimSpace(req.Long) == "" && strings.TrimSpace(req.Details) == "" {
		return nil, errors.New("alt text cannot be empty")
	}
	args := []string{"alt", "set", req.Key, a.paperDir}
	if strings.TrimSpace(req.Alt) != "" {
		args = append(args, "--alt", req.Alt)
	}
	if strings.TrimSpace(req.Long) != "" {
		args = append(args, "--long", req.Long)
	}
	if strings.TrimSpace(req.Details) != "" {
		args = append(args, "--details", req.Details)
	}
	return args, nil
}

var allowedFormatFlags = []string{
	"--html", "--markdown", "--typst", "--typst-layout", "--epub",
	"--pdf-ua", "--json", "--json-gz", "--all", "--accessible",
}

func (a *app) buildConvertArgs(req runRequest) ([]string, error) {
	args := []string{a.target}
	for _, f := range req.Formats {
		if !slices.Contains(allowedFormatFlags, f) {
			return nil, fmt.Errorf("unsupported format flag: %q", f)
		}
		args = append(args, f)
	}
	if req.Split != "" {
		if req.Split != "chapters" && req.Split != "none" {
			return nil, fmt.Errorf("invalid split mode: %q", req.Split)
		}
		args = append(args, "--split", req.Split)
	}
	switch req.Synctex {
	case "":
	case "word":
		args = append(args, "--synctex")
	case "native":
		args = append(args, "--synctex-native")
	case "none":
		args = append(args, "--no-synctex")
	default:
		return nil, fmt.Errorf("invalid synctex mode: %q", req.Synctex)
	}
	if req.NoSourceFonts {
		args = append(args, "--no-source-fonts")
	}
	if req.NoCache {
		args = append(args, "--no-cache")
	}
	if req.Hermetic {
		args = append(args, "--hermetic")
	}
	return a.appendOutput(args, req.Output), nil
}

func (a *app) appendOutput(args []string, override string) []string {
	out := strings.TrimSpace(override)
	if out == "" {
		out = a.outputDir
	}
	if out != "" {
		args = append(args, "-o", out)
	}
	return args
}

func validateFigureKey(key string) error {
	if key == "" || strings.HasPrefix(key, "-") || strings.ContainsAny(key, "/\\\x00") || strings.Contains(key, "..") {
		return fmt.Errorf("invalid figure key: %q", key)
	}
	return nil
}

func formatCommand(bin string, args []string) string {
	parts := make([]string, 0, len(args)+1)
	parts = append(parts, shellQuote(bin))
	for _, arg := range args {
		parts = append(parts, shellQuote(arg))
	}
	return strings.Join(parts, " ")
}

func shellQuote(s string) string {
	if s == "" {
		return "''"
	}
	safe := true
	for _, ch := range s {
		if !isSafeShellRune(ch) {
			safe = false
			break
		}
	}
	if safe {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func isSafeShellRune(ch rune) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') ||
		strings.ContainsRune("@%_+=:,./-", ch)
}
