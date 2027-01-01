package engine

import (
	"fmt"
	"strings"
)

// describersLine loads the module that reads the descriptions an author writes as an argument of a macro of their own, behind the
// collector, and names each macro and argument to it (the setting description_macros, decision 277). "" without the setting: such a build
// is what it was. Each entry is NAME=ARGUMENT, checked where the setting is read.
func describersLine(macros []string) string {
	if len(macros) == 0 {
		return ""
	}
	var line strings.Builder
	line.WriteString("\\AddToHook{begindocument/before}{\\RequirePackage{relatex-describers}")
	for _, macro := range macros {
		name, argument, _ := strings.Cut(macro, "=")
		_, _ = fmt.Fprintf(&line, "\\csname ltd@describer\\endcsname{%s}{%s}", name, argument)
	}
	line.WriteString("}\n")
	return line.String()
}
