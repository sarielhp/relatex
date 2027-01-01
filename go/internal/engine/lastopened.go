package engine

import (
	"path/filepath"
	"slices"
	"strings"
)

// lastOpened is the one of the files that TeX opened last, by the record of the build beside its working directory: a copy of a
// chapter, never read, has the same line. The first one when there is no record.
func lastOpened(source string, names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	records, _ := filepath.Glob(filepath.Join(filepath.Dir(source), "output", "*.fls"))
	if len(records) != 1 {
		return names[0]
	}
	opened := lines(readLog(records[0]))
	for _, line := range slices.Backward(opened) {
		path, input := strings.CutPrefix(strings.TrimSpace(line), "INPUT ")
		found := ""
		for _, name := range names {
			if input && strings.HasSuffix("/"+strings.TrimPrefix(path, "./"), "/"+name) && len(name) > len(found) {
				found = name
			}
		}
		if found != "" {
			return found
		}
	}
	return ""
}
