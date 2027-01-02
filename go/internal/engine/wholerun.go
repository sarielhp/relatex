package engine

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
)

// RunWhole runs the whole document, with a wrapper that does not end it: once with each set of compatibility shims its log asks for, and
// until the auxiliary files say the same as before (or as often as a conversion would), so that what depends on a reference is as in a finished paper. The paper's own errors
// do not stop it. What a module wrote stands in Output.
func (r PreambleRun) RunWhole() (PreambleResult, error) {
	var shims []CompatRequest
	wrapper := r.Wrapper
	for passes := 1; ; passes++ {
		before := auxiliaries(r.Output)
		result, err := r.Run()
		if err != nil || result.TimedOut {
			return result, err
		}
		if err := os.RemoveAll(filepath.Join(r.Source, collectorDirectory)); err != nil {
			return result, err
		}
		found := len(shims)
		for _, request := range compatibilityRequests(readLog(result.Log)) {
			if !hasShim(shims, request.Shim) {
				shims = append(shims, request)
			}
		}
		if len(shims) == found && (maps.Equal(before, auxiliaries(r.Output)) || passes >= mostPasses) {
			return result, nil
		}
		if len(shims) == found {
			continue
		}
		passes = 0
		names := make([]string, len(shims))
		for index, shim := range shims {
			names[index] = shim.Shim
		}
		r.Wrapper = "\\RequirePackage[" + strings.Join(names, ",") + "]{relatex-compat}\n" + wrapper
	}
}

// auxiliaries are the auxiliary files of a run, those of the chapters too (\include).
func auxiliaries(directory string) map[string]string {
	found := map[string]string{}
	_ = filepath.WalkDir(directory, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && filepath.Ext(path) == ".aux" {
			data, _ := os.ReadFile(path)
			found[path] = string(data)
		}
		return nil
	})
	return found
}
