package overload

import (
	"os"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/globalconfig"
	"github.com/sarielhp/relatex/internal/ojson"
)

// Setting is the section of the global configuration this package reads.
const Setting = "overload_stop"

// ConfigPath is the file Setting is in.
func ConfigPath() string { return globalconfig.Path() }

// Configure follows the global configuration's section, already checked; without one the check is off.
// A test binary keeps what EnableInTests chose: its tests read configurations of their own.
func Configure(section any) {
	if !testing.Testing() {
		Enable(limitsOf(section))
	}
}

// EnableInTests turns the check on in a Go test binary when the user's configuration has it on: this
// repository's tests can overload a computer as well as relatex can. A file that does not read
// leaves it off.
func EnableInTests() {
	if !testing.Testing() {
		return
	}
	data, err := os.ReadFile(ConfigPath())
	if err != nil {
		return
	}
	value, err := ojson.Decode(strings.NewReader(globalconfig.StripComments(string(data))))
	if err != nil {
		return
	}
	values, _ := value.(ojson.Object)
	Enable(limitsOf(values.Get(Setting)))
}

// limitsOf is the section's limits, or nil when it does not turn the check on.
func limitsOf(value any) *Limits {
	section, ok := value.(ojson.Object)
	if !ok || section.Get("enabled") != true {
		return nil
	}
	return &Limits{
		LoadPerCore:       limit(section, "load_per_core", DefaultLimits.LoadPerCore),
		FreeMemoryPercent: limit(section, "free_memory_percent", DefaultLimits.FreeMemoryPercent),
	}
}

// limit is a section's number: null is no limit, an absent one the default.
func limit(section ojson.Object, name string, standard float64) float64 {
	if !section.Has(name) {
		return standard
	}
	number, _ := Number(section.Get(name))
	return number
}

// Number is a decoded JSON number.
func Number(value any) (number float64, ok bool) {
	switch typed := value.(type) {
	case int64:
		return float64(typed), true
	case float64:
		return typed, true
	case canonjson.Float:
		return float64(typed), true
	}
	return 0, false
}
