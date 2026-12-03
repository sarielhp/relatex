package engine

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/command"
)

// Seed keys encode positional tuples. Keep their order and the distinction
// between the file inventory and the ordered lists of path/digest pairs.
func dependencyPairs(files []Dependency) []any {
	pairs := make([]any, len(files))
	for i, file := range files {
		pairs[i] = []any{file.Path, file.SHA256}
	}
	return pairs
}

type settledState struct {
	SchemaVersion    string            `json:"schema_version"`
	Key              string            `json:"key"`
	Bibliography     string            `json:"bibliography"`
	CompatibilityKey string            `json:"compatibility_key"`
	Compatibility    []CompatRequest   `json:"compatibility"`
	Files            map[string]string `json:"files"`
}

type settleReport struct {
	SchemaVersion string
	Key           string
	Status        string
	Reason        string
	Passes        *int64
	Files         *int
	Seconds       float64
}

// seedDirectory identifies a paper independently of other tools' outputs beside it.
// Without an origin only the snapshot identifies otherwise identical main file names.
func seedDirectory(manifest Manifest, main, origin string) string {
	parts := []any{main, origin}
	if origin == "" {
		files := make(map[string]string, len(manifest.Files))
		for _, file := range manifest.Files {
			files[file.Path] = file.SHA256
		}
		parts = append(parts, manifest.ZipSHA256, canonjson.StringMap(files))
	}
	return filepath.Join(command.CacheRoot(), "settled", seedDigest(parts)[:16])
}

// settleKey is what a settled build depends on: the main file, every source file's content
// and the toolchain. An unchanged paper reuses its settled build without running TeX.
func (p *Probe) settleKey() string {
	files := []any{}
	for _, file := range p.manifest.Files {
		files = append(files, []any{file.Path, file.SHA256, file.Directory})
	}
	return seedDigest([]any{settleVersion, p.main, files, p.doctor.Fingerprint(), p.options.CompatibilityKey})
}

// Bind requests to the environment and preamble in which discovery selected them.
func (p *Probe) keptLayerKey(requests []CompatRequest) string {
	parts := []any{p.options.CompatibilityKey, recordList(requests)}
	if len(requests) != 0 {
		parts = append(parts, p.doctor.Fingerprint(), dependencyPairs(p.layerInputs()))
	}
	return seedDigest(parts)
}

func seedDigest(parts []any) string {
	key, err := canonjson.Digest(parts)
	check(err)
	return key
}

func readSettledState(path string) (settledState, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return settledState{}, false
	}
	var state settledState
	if json.Unmarshal(data, &state) != nil || !validCompatibility(state.Compatibility) {
		return settledState{}, false
	}
	// A kept instrumented seed always records the layer, including an explicit empty list.
	if state.Bibliography != "" && (state.Compatibility == nil || state.CompatibilityKey == "") {
		return settledState{}, false
	}
	return state, true
}

func writeSettledState(path string, state settledState) {
	m := map[string]any{"schema_version": state.SchemaVersion, "key": state.Key, "files": canonjson.StringMap(state.Files)}
	if state.Bibliography != "" {
		m["bibliography"] = state.Bibliography
		m["compatibility_key"] = state.CompatibilityKey
		m["compatibility"] = recordList(state.Compatibility)
	}
	writeJSON(path, m)
}

func writeSettleReport(path string, report settleReport) {
	m := map[string]any{
		"schema_version": report.SchemaVersion,
		"key":            report.Key,
		"status":         report.Status,
		"seconds":        report.Seconds,
	}
	if report.Reason != "" {
		m["reason"] = report.Reason
	}
	if report.Passes != nil {
		m["passes"] = *report.Passes
	}
	if report.Files != nil {
		m["files"] = *report.Files
	}
	writeJSON(path, m)
}
