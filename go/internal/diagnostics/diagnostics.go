// Package diagnostics is the Go port of Relatex::Diagnostics: compiler-style export
// diagnostics, each a stable code, a severity, a message and the affected element.
// profiles/diagnostics.json gives each code its default severity and, for a measured
// deviation, thresholds that choose the severity from its magnitude. Strict mode
// reproduces fail-closed export: anything above "whatever" stops the export.
package diagnostics

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/rubynum"
	"github.com/sarielhp/relatex/internal/stagefail"
)

// Levels is Diagnostics::LEVELS, most severe first.
var Levels = []string{"fatal", "error", "alert", "warning", "whatever"}

// Version is Diagnostics::VERSION.
const Version = "diagnostics-1"

// Place is one key of an entry's location, in the order it was given.
type Place struct {
	Key   string
	Value any
}

// Diagnostics collects the entries of one export.
type Diagnostics struct {
	profile   map[string]any
	overrides map[string]string
	strict    bool
	entries   []map[string]any
	// orders keeps each entry's location keys in the order given, for Lines.
	orders [][]Place
}

// LoadProfile reads ROOT/profiles/diagnostics.json.
func LoadProfile(root string) (map[string]any, error) {
	file, err := os.Open(filepath.Join(root, "profiles", "diagnostics.json"))
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	value, err := canonjson.Decode(file)
	if err != nil {
		return nil, err
	}
	profile, ok := value.(map[string]any)
	if !ok {
		return nil, errors.New("diagnostics profile is not an object")
	}
	return profile, nil
}

// New is Diagnostics.new(overrides:, strict:, profile:).
func New(profile map[string]any, overrides map[string]string, strict bool) *Diagnostics {
	for _, level := range overrides {
		if !slices.Contains(Levels, level) {
			stagefail.Fail("Unknown diagnostic level: %s", level)
		}
	}
	return &Diagnostics{profile: profile, overrides: overrides, strict: strict, entries: []map[string]any{}}
}

// Add is Diagnostics#add; magnitude is nil without one.
func (d *Diagnostics) Add(code, message string, magnitude any, location ...Place) map[string]any {
	level := d.Level(code, magnitude)
	if d.strict && level != "whatever" {
		stagefail.Fail("%s: %s", code, message)
	}
	entry := map[string]any{"code": code, "level": level, "message": message}
	if truthy(magnitude) {
		entry["magnitude"] = magnitude
	}
	if len(location) > 0 {
		places := map[string]any{}
		for _, place := range location {
			places[place.Key] = place.Value
		}
		entry["location"] = places
	}
	d.entries = append(d.entries, entry)
	d.orders = append(d.orders, location)
	return entry
}

func truthy(value any) bool { return value != nil && value != false }

// Level is Diagnostics#level.
func (d *Diagnostics) Level(code string, magnitude any) string {
	codesVal, hasCodes := d.profile["codes"]
	if !hasCodes {
		panic(stagefail.Failure{Message: `key not found: "codes"`, Lookup: true})
	}
	codes, ok := codesVal.(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", codesVal)
	}
	spec, ok := codes[code].(map[string]any)
	if !ok {
		stagefail.Fail("Unregistered diagnostic code: %s", code)
	}
	if level, overridden := d.overrides[code]; overridden {
		return level
	}
	if truthy(magnitude) {
		size, _ := rubynum.Number(magnitude)
		thresholds, _ := spec["thresholds"].([]any)
		for _, value := range thresholds {
			row, isRow := value.(map[string]any)
			if !isRow {
				stagefail.Fail("expected an object, got %T", value)
			}
			upTo, hasBound := row["up_to"]
			if !hasBound {
				panic(stagefail.Failure{Message: `key not found: "up_to"`, Lookup: true})
			}
			bound, _ := rubynum.Number(upTo)
			if size <= bound {
				return requireString(row, "level")
			}
		}
	}
	return requireString(spec, "level")
}

func requireString(m map[string]any, key string) string {
	raw, ok := m[key]
	if !ok {
		panic(stagefail.Failure{Message: fmt.Sprintf("key not found: %q", key), Lookup: true})
	}
	text, ok := raw.(string)
	if !ok {
		stagefail.Fail("expected a string, got %T", raw)
	}
	return text
}

// Entries are the entries as JSON values.
func (d *Diagnostics) Entries() []any {
	result := make([]any, len(d.entries))
	for index, entry := range d.entries {
		result[index] = entry
	}
	return result
}

// Counts is Diagnostics#counts.
func (d *Diagnostics) Counts() map[string]any {
	counts := map[string]any{}
	for _, level := range Levels {
		count := int64(0)
		for _, entry := range d.entries {
			if entry["level"] == level {
				count++
			}
		}
		counts[level] = count
	}
	return counts
}

// Lines is Diagnostics#lines: "page 3 · label sec:x: alert[label.unresolved_owner]:
// message", most severe first; identical diagnostics print once with their count.
func (d *Diagnostics) Lines(minimum string) []string {
	type tally struct {
		line  string
		level int
		count int
	}
	tallies := []*tally{}
	seen := map[string]*tally{}
	for position, entry := range d.entries {
		levelText := requireString(entry, "level")
		level := slices.Index(Levels, levelText)
		if level > slices.Index(Levels, minimum) {
			continue
		}
		line := describe(entry, d.orders[position])
		if found, ok := seen[line]; ok {
			found.count++
			continue
		}
		item := &tally{line: line, level: level, count: 1}
		seen[line] = item
		tallies = append(tallies, item)
	}
	slices.SortStableFunc(tallies, func(a, b *tally) int { return a.level - b.level })
	lines := make([]string, len(tallies))
	for index, item := range tallies {
		lines[index] = item.line
		if item.count > 1 {
			lines[index] = fmt.Sprintf("%s (×%d)", item.line, item.count)
		}
	}
	return lines
}

func describe(entry map[string]any, order []Place) string {
	places := make([]string, len(order))
	for index, place := range order {
		places[index] = fmt.Sprintf("%s %v", place.Key, place.Value)
	}
	place := strings.Join(places, " · ")
	if place == "" {
		place = "paper"
	}
	return fmt.Sprintf("%s: %s[%s]: %s", place, entry["level"], entry["code"], entry["message"])
}

// Map is Diagnostics#to_h.
func (d *Diagnostics) Map() map[string]any {
	return map[string]any{"schema_version": Version, "counts": d.Counts(), "entries": d.Entries()}
}
