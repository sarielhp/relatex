package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRatchetPassesAndRejectsFileGrowth(t *testing.T) {
	result := analyzeFixture(t)
	dir := t.TempDir()
	baselinePath := filepath.Join(dir, "baseline.json")
	if err := writeBaselineFile(result, baselinePath); err != nil {
		t.Fatalf("writeBaselineFile: %v", err)
	}
	if err := checkRatchet(result, baselinePath); err != nil {
		t.Fatalf("checkRatchet on baseline: %v", err)
	}
	changedDir := t.TempDir()
	writeSource(t, changedDir, "fixture.go", fixtureSource(t))
	writeSource(t, changedDir, "extra.go", "package fixture\n\nfunc extra(e *exporter) int { return e.count }\n")
	units := writeUnits(t, changedDir, `{"units":{"core":["fixture.go"],"extra":["extra.go"]}}`)
	changed, err := analyze(changedDir, units)
	if err != nil {
		t.Fatalf("analyze changed: %v", err)
	}
	err = checkRatchet(changed, baselinePath)
	if err == nil {
		t.Fatal("checkRatchet accepted file growth")
	}
	if !strings.Contains(err.Error(), "extra.go fields_read grew: 0 -> 1") {
		t.Fatalf("growth error = %v, want extra.go fields_read growth", err)
	}
}

func TestRatchetRejectsExporterFieldGrowth(t *testing.T) {
	result := analyzeFixture(t)
	dir := t.TempDir()
	baselinePath := filepath.Join(dir, "baseline.json")
	if err := writeBaselineFile(result, baselinePath); err != nil {
		t.Fatalf("writeBaselineFile: %v", err)
	}
	changedDir := t.TempDir()
	changedSource := strings.Replace(fixtureSource(t), "count  int\n", "count  int\n\textra  int\n", 1)
	changedSource = strings.Replace(changedSource, "func (e *exporter) also() { e.shared = 2 }",
		"func (e *exporter) also() { e.shared = 2; e.extra = 1 }", 1)
	writeSource(t, changedDir, "fixture.go", changedSource)
	units := writeUnits(t, changedDir, `{"units":{"core":["fixture.go"]}}`)
	changed, err := analyze(changedDir, units)
	if err != nil {
		t.Fatalf("analyze changed: %v", err)
	}
	err = checkRatchet(changed, baselinePath)
	if err == nil {
		t.Fatal("checkRatchet accepted exporter field growth")
	}
	if !strings.Contains(err.Error(), "field count grew: 5 -> 6") {
		t.Fatalf("growth error = %v, want field count growth", err)
	}
}

func TestRatchetRejectsUnresolvedGrowth(t *testing.T) {
	source := `package sample

type exporter struct {
	shared int
}

func (e *exporter) run() { _ = missing.shared }
func (e *exporter) helper() {}
`
	result := analyzeSingleFile(t, "sample.go", source, `{"units":{"sample":["sample.go"]}}`)
	dir := t.TempDir()
	baselinePath := filepath.Join(dir, "baseline.json")
	if err := writeBaselineFile(result, baselinePath); err != nil {
		t.Fatalf("writeBaselineFile: %v", err)
	}
	if err := checkRatchet(result, baselinePath); err != nil {
		t.Fatalf("checkRatchet on baseline: %v", err)
	}
	changedSource := strings.Replace(source, "missing.shared", "other.shared", 1)
	changed := analyzeSingleFile(t, "sample.go", changedSource, `{"units":{"sample":["sample.go"]}}`)
	if err := checkRatchet(changed, baselinePath); err != nil {
		t.Fatalf("same unresolved count must pass: %v", err)
	}
	changedSource = strings.Replace(source, "_ = missing.shared", "_ = other.shared; _ = another.shared", 1)
	changed = analyzeSingleFile(t, "sample.go", changedSource, `{"units":{"sample":["sample.go"]}}`)
	err := checkRatchet(changed, baselinePath)
	if err == nil {
		t.Fatal("checkRatchet accepted unresolved growth")
	}
	if !strings.Contains(err.Error(), "unresolved receivers grew: 1 -> 2") {
		t.Fatalf("growth error = %v, want unresolved growth", err)
	}
}

func TestRatchetRequiresBaseline(t *testing.T) {
	result := analyzeFixture(t)
	missing := filepath.Join(t.TempDir(), "missing.json")
	if err := checkRatchet(result, missing); err == nil {
		t.Fatal("checkRatchet accepted a missing baseline")
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("missing baseline was created: %v", err)
	}
}

func TestHostRatchetPassesOnBaseline(t *testing.T) {
	result := analyzeHostFixture(t)
	baselinePath := filepath.Join(t.TempDir(), "baseline.json")
	if err := writeBaselineFile(result, baselinePath); err != nil {
		t.Fatalf("writeBaselineFile: %v", err)
	}
	if err := checkRatchet(result, baselinePath); err != nil {
		t.Fatalf("checkRatchet on host baseline: %v", err)
	}
}

func TestRatchetRejectsHostMethodGrowth(t *testing.T) {
	result := analyzeHostFixture(t)
	baselinePath := filepath.Join(t.TempDir(), "baseline.json")
	if err := writeBaselineFile(result, baselinePath); err != nil {
		t.Fatalf("writeBaselineFile: %v", err)
	}
	dir := copyHostFixture(t)
	replaceFixtureFile(t, filepath.Join(dir, "core", "core.go"),
		"\tOwn(id string) int\n}",
		"\tOwn(id string) int\n\tExtra(name string) string\n}")
	replaceFixtureFile(t, filepath.Join(dir, "fixture.go"),
		"func (h *driver) Own(id string) int {\n\treturn h.e.ownedRead()\n}",
		"func (h *driver) Own(id string) int {\n\treturn h.e.ownedRead()\n}\n\nfunc (h *driver) Extra(name string) string { return \"\" }")
	changed, err := analyze(dir, filepath.Join(dir, "units.json"))
	if err != nil {
		t.Fatalf("analyze changed: %v", err)
	}
	err = checkRatchet(changed, baselinePath)
	if err == nil {
		t.Fatal("checkRatchet accepted host method growth")
	}
	if !strings.Contains(err.Error(), "renderer method count grew: 5 -> 6") {
		t.Fatalf("growth error = %v, want renderer method count growth", err)
	}
}

func TestRatchetRejectsSubpackageFieldsGrowth(t *testing.T) {
	result := analyzeHostFixture(t)
	baselinePath := filepath.Join(t.TempDir(), "baseline.json")
	if err := writeBaselineFile(result, baselinePath); err != nil {
		t.Fatalf("writeBaselineFile: %v", err)
	}
	dir := copyHostFixture(t)
	replaceFixtureFile(t, filepath.Join(dir, "panels", "panels.go"),
		"\t_ = ctx.Renderer().Read(\"direct\")",
		"\t_ = ctx.Renderer().Read(\"direct\")\n\t_ = ctx.Renderer().Own(\"grow\")")
	changed, err := analyze(dir, filepath.Join(dir, "units.json"))
	if err != nil {
		t.Fatalf("analyze changed: %v", err)
	}
	err = checkRatchet(changed, baselinePath)
	if err == nil {
		t.Fatal("checkRatchet accepted sub-package fields growth")
	}
	if !strings.Contains(err.Error(), "sub-package panels fields_reached grew: 8 -> 9") {
		t.Fatalf("growth error = %v, want sub-package panels growth", err)
	}
}

func TestRatchetRejectsNewSubpackage(t *testing.T) {
	result := analyzeHostFixture(t)
	baselinePath := filepath.Join(t.TempDir(), "baseline.json")
	if err := writeBaselineFile(result, baselinePath); err != nil {
		t.Fatalf("writeBaselineFile: %v", err)
	}
	dir := copyHostFixture(t)
	extraDir := filepath.Join(dir, "extra")
	if err := os.MkdirAll(extraDir, 0o755); err != nil {
		t.Fatalf("create extra dir: %v", err)
	}
	writeSource(t, extraDir, "extra.go", "package extra\n\nfunc helper() int { return 1 }\n")
	changed, err := analyze(dir, filepath.Join(dir, "units.json"))
	if err != nil {
		t.Fatalf("analyze changed: %v", err)
	}
	err = checkRatchet(changed, baselinePath)
	if err == nil {
		t.Fatal("checkRatchet accepted a new sub-package")
	}
	if !strings.Contains(err.Error(), "new sub-package extra: run --write-baseline after review") {
		t.Fatalf("growth error = %v, want new sub-package message", err)
	}
}

func TestRatchetRejectsBaselineMissingHostKeys(t *testing.T) {
	result := analyzeHostFixture(t)
	for _, missing := range []string{"renderer_method_count", "ctx_slot_count", "service_fields", "service_mutators", "subpackages"} {
		t.Run(missing, func(t *testing.T) {
			baselinePath := filepath.Join(t.TempDir(), "baseline.json")
			if err := writeBaselineFile(result, baselinePath); err != nil {
				t.Fatalf("writeBaselineFile: %v", err)
			}
			content, err := os.ReadFile(baselinePath)
			if err != nil {
				t.Fatalf("read baseline: %v", err)
			}
			var raw map[string]any
			if unmarshalErr := json.Unmarshal(content, &raw); unmarshalErr != nil {
				t.Fatalf("unmarshal baseline: %v", unmarshalErr)
			}
			delete(raw, missing)
			updated, marshalErr := json.MarshalIndent(raw, "", "  ")
			if marshalErr != nil {
				t.Fatalf("marshal baseline: %v", marshalErr)
			}
			if writeErr := os.WriteFile(baselinePath, append(updated, '\n'), 0o644); writeErr != nil {
				t.Fatalf("write baseline: %v", writeErr)
			}
			checkErr := checkRatchet(result, baselinePath)
			if checkErr == nil {
				t.Fatalf("checkRatchet accepted baseline without %s", missing)
			}
			if !strings.Contains(checkErr.Error(), missing) || !strings.Contains(checkErr.Error(), "--write-baseline") {
				t.Fatalf("missing-key error = %v, want %s and --write-baseline", checkErr, missing)
			}
		})
	}
}

func TestRatchetRejectsEnvReachWithoutEnvParameter(t *testing.T) {
	dir := copyHostFixture(t)
	replaceFixtureFile(t, filepath.Join(dir, "core", "core.go"),
		"\tOwn(id string) int\n}",
		"\tOwn(id string) int\n\tLeak(name string) string\n}")
	replaceFixtureFile(t, filepath.Join(dir, "fixture.go"),
		"func (e *exporter) ownedRead() int { return e.owned }",
		"func (e *exporter) ownedRead() int { return e.owned }\n\nfunc (e *exporter) leak(name string) string {\n\te.env = core.Env{}\n\treturn name\n}")
	replaceFixtureFile(t, filepath.Join(dir, "fixture.go"),
		"func (h *driver) Own(id string) int {\n\treturn h.e.ownedRead()\n}",
		"func (h *driver) Own(id string) int {\n\treturn h.e.ownedRead()\n}\n\nfunc (h *driver) Leak(name string) string {\n\treturn h.e.leak(name)\n}")
	changed, err := analyze(dir, filepath.Join(dir, "units.json"))
	if err != nil {
		t.Fatalf("analyze changed: %v", err)
	}
	baselinePath := filepath.Join(t.TempDir(), "baseline.json")
	if writeErr := writeBaselineFile(changed, baselinePath); writeErr != nil {
		t.Fatalf("writeBaselineFile: %v", writeErr)
	}
	err = checkRatchet(changed, baselinePath)
	if err == nil {
		t.Fatal("checkRatchet accepted a Renderer method reaching env without an env parameter")
	}
	for _, needle := range []string{"Leak", "driver.Leak -> exporter.leak", "env"} {
		if !strings.Contains(err.Error(), needle) {
			t.Fatalf("env error = %v, want %q", err, needle)
		}
	}
}
