package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func analyzeServicesFixture(t *testing.T) *analysisResult {
	t.Helper()
	result, err := analyze("testdata/services", "testdata/services/units.json")
	if err != nil {
		t.Fatalf("analyze services fixture: %v", err)
	}
	return result
}

func serviceByName(t *testing.T, result *analysisResult, slot string) serviceInfo {
	t.Helper()
	for _, service := range result.Services {
		if service.Slot == slot {
			return service
		}
	}
	t.Fatalf("no service %s in %+v", slot, result.Services)
	return serviceInfo{}
}

func TestRendererMethodsCountEmbeddedInterface(t *testing.T) {
	result := analyzeServicesFixture(t)
	if got := len(result.RendererMethods); got != 2 {
		t.Fatalf("renderer methods = %d, want Render and the embedded Nested", got)
	}
}

func TestCtxSlotsAndServiceFields(t *testing.T) {
	result := analyzeServicesFixture(t)
	if len(result.Slots) != 7 {
		t.Fatalf("slots = %+v, want 7 (the unexported renderer included)", result.Slots)
	}
	want := map[string]slotInfo{
		"Counters": {Type: "Counters", Service: true, Fields: 3},
		"Labels":   {Type: "Labels", Service: true, Fields: 2},
		"Widths":   {Type: "Widths", Service: true, Fields: 2},
		"Theorems": {Type: "Theorems"},
		"Math":     {Type: "*typstmath.MathWriter"},
		"Level":    {Type: "int"},
		"renderer": {Type: "Renderer"},
	}
	for _, slot := range result.Slots {
		expected := want[slot.Name]
		expected.Name = slot.Name
		if slot != expected {
			t.Errorf("slot %s = %+v, want %+v", slot.Name, slot, expected)
		}
	}
	if len(result.Services) != 3 {
		t.Fatalf("services = %+v, want Counters, Labels and Widths", result.Services)
	}
}

func TestMutatingMethodsFixpoint(t *testing.T) {
	result := analyzeServicesFixture(t)
	if got := strings.Join(serviceByName(t, result, "Counters").Mutating, ","); got != "Bump,Next" {
		t.Errorf("Counters mutating = %s, want Bump (calls Next) and Next, not Peek or the value-receiver Copy", got)
	}
	if got := strings.Join(serviceByName(t, result, "Labels").Mutating, ","); got != "Drop,Set" {
		t.Errorf("Labels mutating = %s, want Drop (delete) and Set (map store), not Get", got)
	}
	if got := len(serviceByName(t, result, "Widths").Mutating); got != 0 {
		t.Errorf("Widths has %d mutating methods, want 0", got)
	}
}

func TestMutatorPackages(t *testing.T) {
	result := analyzeServicesFixture(t)
	want := map[string]string{
		// core: c.Counters.Next in Ctx.Reset; typstsource: e.ctx.Counters.Bump (a call through e.ctx); Peek and Copy
		// in panels, the test file and testdata do not count.
		"Counters": "core,typstsource",
		// Get in the writer package is no mutation; Set and Drop in two packages, one nested.
		"Labels": "deep/inner,panels",
		// A direct field write through the slot.
		"Widths": "panels",
	}
	for slot, packages := range want {
		if got := strings.Join(serviceByName(t, result, slot).Packages, ","); got != packages {
			t.Errorf("%s mutator packages = %s, want %s", slot, got, packages)
		}
	}
}

func TestServiceReports(t *testing.T) {
	result := analyzeServicesFixture(t)
	data, err := json.MarshalIndent(buildReportJSON(result), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	for _, needle := range []string{`"ctx_slots": [`, `"services": [`, `"mutator_packages": [`, `"mutating_methods": [`} {
		if !strings.Contains(string(data), needle) {
			t.Errorf("JSON report lacks %s", needle)
		}
	}
	markdown := renderMarkdown(result)
	for _, needle := range []string{"## Ctx slots", "| `Theorems` | `Theorems` | not a service |", "| `Counters` | `Counters` | 3 |",
		"## Service mutators", "| `Labels` | Drop, Set | 2: deep/inner, panels |"} {
		if !strings.Contains(markdown, needle) {
			t.Errorf("Markdown report lacks %q", needle)
		}
	}
}

// serviceChange edits a copy of the services fixture to grow one measure; want is the growth message.
type serviceChange struct {
	name string
	edit func(t *testing.T, dir string)
	want string
}

func serviceChanges() []serviceChange {
	core := func(old, replacement string) func(*testing.T, string) {
		return func(t *testing.T, dir string) {
			replaceFixtureFile(t, filepath.Join(dir, "core", "core.go"), old, replacement)
		}
	}
	return []serviceChange{
		{"renderer method", core("\tScope\n}", "\tScope\n\tPage() int\n}"), "renderer method count grew: 2 -> 3"},
		{"ctx slot", core("\tLevel    int\n", "\tLevel    int\n\tDepth    int\n"), "Ctx slot count grew: 7 -> 8"},
		{"service field", core("\tpos   int\n", "\tpos   int\n\textra int\n"), "service Labels field count grew: 2 -> 3"},
		{"new service", func(t *testing.T, dir string) {
			core("\tLevel    int\n", "\tLevel    int\n\tExtra    *Extra\n")(t, dir)
			core("type Base struct{}", "type Base struct{}\n\ntype Extra struct{ a int }")(t, dir)
		}, "new service Extra"},
		{"mutator call", func(t *testing.T, dir string) {
			replaceFixtureFile(t, filepath.Join(dir, "panels", "panels.go"), "_ = ctx.Counters.Peek()", "ctx.Counters.Next()")
		}, "service Counters mutator packages grew: 2 -> 3 (core, panels, typstsource)"},
		{"mutator write", func(t *testing.T, dir string) {
			replaceFixtureFile(t, filepath.Join(dir, "deep", "inner", "inner.go"), "ctx.Labels.Drop(\"x\")",
				"ctx.Labels.Drop(\"x\")\n\tctx.Widths.MiniRef++")
		}, "service Widths mutator packages grew: 1 -> 2 (deep/inner, panels)"},
	}
}

func copyServicesFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	copyDir(t, "testdata/services", dir)
	return dir
}

func analyzeDir(t *testing.T, dir string) *analysisResult {
	t.Helper()
	result, err := analyze(dir, filepath.Join(dir, "units.json"))
	if err != nil {
		t.Fatalf("analyze %s: %v", dir, err)
	}
	return result
}

func writeBaselineOf(t *testing.T, result *analysisResult) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "baseline.json")
	if err := writeBaselineFile(result, path); err != nil {
		t.Fatalf("writeBaselineFile: %v", err)
	}
	return path
}

func TestServiceRatchetPassesOnBaseline(t *testing.T) {
	result := analyzeServicesFixture(t)
	if err := checkRatchet(result, writeBaselineOf(t, result)); err != nil {
		t.Fatalf("checkRatchet on its own baseline: %v", err)
	}
	baseline, err := os.ReadFile(writeBaselineOf(t, result))
	if err != nil {
		t.Fatal(err)
	}
	for _, needle := range []string{`"ctx_slot_count": 7`, `"Counters": 3`, `"Counters": 2`} {
		if !strings.Contains(string(baseline), needle) {
			t.Errorf("baseline lacks %s", needle)
		}
	}
}

func TestServiceRatchetRejectsGrowth(t *testing.T) {
	baselinePath := writeBaselineOf(t, analyzeServicesFixture(t))
	for _, change := range serviceChanges() {
		t.Run(change.name, func(t *testing.T) {
			dir := copyServicesFixture(t)
			change.edit(t, dir)
			err := checkRatchet(analyzeDir(t, dir), baselinePath)
			if err == nil || !strings.Contains(err.Error(), change.want) {
				t.Fatalf("checkRatchet error = %v, want %q", err, change.want)
			}
		})
	}
}

// A measure that shrinks, or a service that disappears, passes: the baseline is the changed tree's, the check runs
// on the original.
func TestServiceRatchetAcceptsShrink(t *testing.T) {
	original := analyzeServicesFixture(t)
	for _, change := range serviceChanges() {
		t.Run(change.name, func(t *testing.T) {
			dir := copyServicesFixture(t)
			change.edit(t, dir)
			if err := checkRatchet(original, writeBaselineOf(t, analyzeDir(t, dir))); err != nil {
				t.Fatalf("checkRatchet rejected a shrink: %v", err)
			}
		})
	}
}
