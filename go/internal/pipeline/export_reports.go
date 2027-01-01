package pipeline

import (
	"cmp"
	"maps"
	"path/filepath"
	"slices"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/ojson"
)

// summary is VerificationStatus.unverified_generation.
func (c *conversion) summary() ojson.Object {
	losses := []any{}
	rendering := ojson.Object{}
	for _, pair := range c.exports {
		result := asObject(pair.Value())
		if list, ok := ojson.Plain(result.Get("losses")).([]any); ok {
			losses = append(losses, list...)
		}
		status := "generated_unverified"
		if result.Has("compilation") {
			status = "compiled_unverified"
		}
		rendering = append(rendering, ojson.Pair{pair.Key(), ojson.Object{{"status", status}}})
	}
	synctex := c.options.Synctex
	syncStatus, capabilities := "generated_unverified", []any{"synctex." + synctex}
	if synctex == "none" {
		syncStatus, capabilities = "not_requested", []any{}
	}
	summary := ojson.Object{{"qualified", false},
		{"generation", ojson.Object{{"status", "complete"}, {"formats", stringList(c.options.Formats)}}},
		{"rendering", rendering}, {"acceptance", ojson.Object{{"status", "not_requested"}, {"qualified", false}}},
		{"synchronization", ojson.Object{{"mode", synctex}, {"status", syncStatus}}},
		{"unverified_formats", stringList(c.options.Formats)}, {"unverified_capabilities", capabilities}, {"losses", losses}}
	if meanings, ok := c.mathMeaningSummary(); ok {
		summary = summary.Set("math_meanings", meanings)
	}
	return summary
}

func (c *conversion) summaryStatus() string {
	for _, pair := range c.exports {
		if losses, ok := ojson.Plain(asObject(pair.Value()).Get("losses")).([]any); ok && len(losses) > 0 {
			return "degraded"
		}
	}
	return "diagnostic"
}

// report is GeneralConversion#report: the run's state, written as run.json.
func (c *conversion) report(status string, details ojson.Object) ojson.Object {
	stages := make([]any, len(c.pipeline.stages))
	for index, receipt := range c.pipeline.stages {
		row := ojson.Object{}
		for _, key := range []string{"layer", "status", "seconds", "cache", "identity"} {
			if receipt.Has(key) {
				row = append(row, ojson.Pair{key, receipt.Get(key)})
			}
		}
		stages[index] = row
	}
	main := nilString(c.options.Main)
	if c.archive != nil {
		if value, ok := c.archive.Manifest["main"]; ok {
			main = value
		}
	}
	result := ojson.Object{{"status", status}, {"qualified", false},
		{"scope", "General external-JSON conversion; no frozen-paper qualification inferred"},
		{"directory", c.directory}, {"output", nilString(c.output)}, {"outputs", stringList(c.delivered)}, {"product", c.product}, {"stages", stages}, {"input", cmp.Or(c.options.Origin, c.input)}, {"main", main},
		{"engine", c.options.Engine}, {"configuration", c.configuration()}, {"resumed_from", nilString(c.resume)},
		{"prefixes", c.prefixes}, {"degradations", c.degradations}}
	for _, pair := range details {
		result = result.Set(pair.Key(), pair.Value())
	}
	if c.diagnostics != nil {
		result = result.Set("diagnostics", c.diagnosticCounts()).Set("diagnostic_codes", c.diagnosticCodes()).
			Set("diagnostic_lines", stringList(c.diagnostics.Lines("warning")))
	}
	counts := c.generationCounts()
	for _, pair := range counts {
		result = result.Set(pair.Key(), pair.Value())
	}
	if generation, ok := result.Get("generation").(ojson.Object); ok {
		generation = append(ojson.Object{}, generation...)
		for _, pair := range counts {
			generation = generation.Set(pair.Key(), pair.Value())
		}
		result = result.Set("generation", generation)
	}
	writeOrdered(filepath.Join(c.directory, "run.json"), result)
	return result
}

// diagnosticCodes tallies the conversion's diagnostics by code, in code order: those of the
// reconciled paper and those the later stages added (a left-out layout, the browser, the split).
func (c *conversion) diagnosticCodes() ojson.Object {
	tally := map[string]int64{}
	for _, entry := range c.diagnostics.Entries() {
		tally[fetchString(asMap(entry), "code")]++
	}
	result := ojson.Object{}
	for _, code := range slices.Sorted(maps.Keys(tally)) {
		result = append(result, ojson.Pair{code, tally[code]})
	}
	return result
}

func (c *conversion) diagnosticCounts() ojson.Object {
	counts := c.diagnostics.Counts()
	result := ojson.Object{}
	for _, level := range []string{"fatal", "error", "alert", "warning", "whatever"} {
		result = append(result, ojson.Pair{level, counts[level]})
	}
	return result
}

// generationCounts are the engine invocations of this run: none when its builds came from
// the cache.
func (c *conversion) generationCounts() ojson.Object {
	receipt := c.pipeline.receipt("engine")
	if receipt == nil || receipt.Get("status") != "complete" {
		return ojson.Object{}
	}
	cache := asObject(receipt.Get("cache"))
	status := cache.Get("status")
	count := int64(0)
	if status != "hit" && status != "resumed" {
		results, _ := ojson.Plain(receipt.Get("result")).(map[string]any)
		builds, _ := results["results"].(map[string]any)
		for _, build := range builds {
			passes, _ := asMap(build)["passes"].(int64)
			count += passes
		}
	}
	return ojson.Object{{"engine_invocations", count}, {"engine_cache", status}}
}

// kpsewhichFor is the kpsewhich beside an engine.
func kpsewhichFor(engine string) string {
	if path := command.Executable(engine); path != "" {
		return filepath.Join(filepath.Dir(path), "kpsewhich")
	}
	return ""
}
