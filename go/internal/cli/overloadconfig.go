package cli

import (
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/overload"
)

// The "overload_stop" section (decision 209): when relatex stops because the computer is overloaded.
// Global file only: it is about the computer, not about a paper.

func overloadDefaults() ojson.Object {
	return ojson.Object{{"enabled", false}, {"load_per_core", overload.DefaultLimits.LoadPerCore},
		{"free_memory_percent", overload.DefaultLimits.FreeMemoryPercent}}
}

// validateOverload checks the section: "enabled" is true or false, each limit null or a positive
// number, and the memory limit below 100 percent.
func validateOverload(value any, path string) {
	section, ok := value.(ojson.Object)
	if !ok {
		failRuntime("%s: \"%s\" must be an object", path, overload.Setting)
	}
	for _, pair := range section {
		value, expected := pair.Value(), ""
		switch pair.Key() {
		case "enabled":
			if value != true && value != false {
				expected = "true or false"
			}
		case "load_per_core":
			if number, isNumber := overload.Number(value); value != nil && (!isNumber || number <= 0) {
				expected = "null or a number above 0"
			}
		case "free_memory_percent":
			if number, isNumber := overload.Number(value); value != nil && (!isNumber || number <= 0 || number >= 100) {
				expected = "null or a number between 0 and 100"
			}
		default:
			failRuntime("%s: unknown setting \"%s.%s\"", path, overload.Setting, pair.Key())
		}
		if expected != "" {
			failRuntime("%s: \"%s.%s\" must be %s", path, overload.Setting, pair.Key(), expected)
		}
	}
}

// refuseProjectOverload stops a paper's own file from changing the check.
func refuseProjectOverload(values ojson.Object, path string) {
	if values.Has(overload.Setting) {
		failRuntime("%s: \"%s\" may be set only in the global configuration (%s)", path, overload.Setting, globalConfigPath())
	}
}
