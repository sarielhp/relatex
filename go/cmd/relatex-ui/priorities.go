package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
)

// handlePriorities uses the CLI's settings and cache, even for a separately
// selected export. No flags come from the client, including upload consent.
// The report contains paper text and stays off the command event stream.
func (a *app) handlePriorities(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	args := a.reviewProductArgs([]string{"alt", "rank", a.paperDir, "--report"})
	command := formatCommand(a.relatexBin, args)
	ctx, err := a.runner.reserve(r.Context(), command)
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	defer a.runner.release()
	fmt.Printf("$ %s\n", command)
	cmd := exec.CommandContext(ctx, a.relatexBin, args...)
	cmd.Dir = a.paperDir
	data, err := cmd.Output()
	fmt.Printf("[done: exit %d]\n", exitCode(err))
	var report struct {
		Advisory bool `json:"advisory"`
		Upload   bool `json:"allow_upload"`
	}
	if err != nil || json.Unmarshal(data, &report) != nil || !report.Advisory || report.Upload {
		http.Error(w, "Could not read priorities. Check the conversion and run relatex alt rank for details.", http.StatusBadGateway)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeA11yJSON(w, http.StatusOK, json.RawMessage(data))
}
