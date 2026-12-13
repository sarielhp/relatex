package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"

	"github.com/sarielhp/relatex/internal/fspath"
)

type configPayload struct {
	Scope   string `json:"scope"`
	Path    string `json:"path"`
	Exists  bool   `json:"exists"`
	Content string `json:"content"`
}

func globalConfigFile() string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if _, set := os.LookupEnv("XDG_CONFIG_HOME"); !set {
		if runtime.GOOS == "windows" {
			if dir, err := os.UserConfigDir(); err == nil {
				base = dir
			}
		}
		if base == "" {
			base = "~/.config"
		}
	}
	return filepath.Join(fspath.ExpandHome(base), "relatex", "config.jsonc")
}

func (a *app) configFilePath(scope string) (string, error) {
	switch scope {
	case "global":
		return globalConfigFile(), nil
	case "project":
		return filepath.Join(a.paperDir, "relatex", "config.jsonc"), nil
	default:
		return "", fmt.Errorf("invalid config scope: %q", scope)
	}
}

func (a *app) handleConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.handleConfigGet(w, r)
	case http.MethodPost:
		a.handleConfigSave(w, r)
	default:
		http.Error(w, "GET or POST required", http.StatusMethodNotAllowed)
	}
}

func (a *app) handleConfigGet(w http.ResponseWriter, r *http.Request) {
	scope := r.URL.Query().Get("scope")
	if scope == "" {
		scope = "project"
	}
	p, err := a.configFilePath(scope)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	res := configPayload{Scope: scope, Path: p}
	if data, readErr := os.ReadFile(p); readErr == nil {
		res.Exists = true
		res.Content = string(data)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	encodeJSON(w, res)
}

func (a *app) handleConfigSave(w http.ResponseWriter, r *http.Request) {
	var req configPayload
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}
	p, err := a.configFilePath(req.Scope)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := os.WriteFile(p, []byte(req.Content), 0o644); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	fmt.Printf("[saved %s config: %s]\n", req.Scope, p)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	encodeJSON(w, configPayload{Scope: req.Scope, Path: p, Exists: true, Content: req.Content})
}

func readDescriberInfo(paperDir string) DescriberInfo {
	info := DescriberInfo{Uploads: true}
	paths := []string{globalConfigFile(), filepath.Join(paperDir, "relatex", "config.jsonc")}
	for _, p := range paths {
		applyDescriberFile(p, &info)
	}
	info.Configured = len(info.Command) > 0 || info.Endpoint != ""
	return info
}

func applyDescriberFile(p string, info *DescriberInfo) {
	data, err := os.ReadFile(p)
	if err != nil {
		return
	}
	var root map[string]any
	if json.Unmarshal(stripJSONCComments(data), &root) != nil {
		return
	}
	sec, ok := root["alt_text"].(map[string]any)
	if !ok {
		return
	}
	if cmd := stringSlice(sec["command"]); len(cmd) > 0 {
		info.Command = cmd
	}
	if v, ok := sec["endpoint"].(string); ok && v != "" {
		info.Endpoint = v
	}
	if v, ok := sec["model"].(string); ok && v != "" {
		info.Model = v
	}
	if m := stringSlice(sec["models"]); len(m) > 0 {
		info.Models = m
	}
	if v, ok := sec["uploads"].(bool); ok {
		info.Uploads = v
	}
}

func stringSlice(v any) []string {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if s, ok := item.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out
}

func stripJSONCComments(src []byte) []byte {
	out := make([]byte, 0, len(src))
	for i := 0; i < len(src); i++ {
		switch {
		case src[i] == '"':
			end := stringEnd(src, i)
			out = append(out, src[i:end]...)
			i = end - 1
		case src[i] == '/' && i+1 < len(src) && src[i+1] == '/':
			for i < len(src) && src[i] != '\n' {
				i++
			}
			if i < len(src) {
				out = append(out, '\n')
			}
		case src[i] == '/' && i+1 < len(src) && src[i+1] == '*':
			i += 2
			for i+1 < len(src) && (src[i] != '*' || src[i+1] != '/') {
				i++
			}
			i++
		default:
			out = append(out, src[i])
		}
	}
	return out
}

// stringEnd returns the index just past the JSON string that opens at start (or len(src) when it
// never closes), honouring backslash escapes.
func stringEnd(src []byte, start int) int {
	for i := start + 1; i < len(src); i++ {
		switch src[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return len(src)
}
