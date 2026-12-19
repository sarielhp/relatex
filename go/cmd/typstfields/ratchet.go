package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

type baselineFile struct {
	FieldsRead    int `json:"fields_read"`
	FieldsWritten int `json:"fields_written"`
}

type baselineSubpackage struct {
	FieldsReached int `json:"fields_reached"`
}

type baselineData struct {
	Exporter            string                        `json:"exporter"`
	FieldCount          int                           `json:"field_count"`
	UnresolvedCount     int                           `json:"unresolved_count"`
	RendererMethodCount int                           `json:"renderer_method_count"`
	CtxSlotCount        int                           `json:"ctx_slot_count"`
	ServiceFields       map[string]int                `json:"service_fields"`
	ServiceMutators     map[string]int                `json:"service_mutators"`
	Subpackages         map[string]baselineSubpackage `json:"subpackages"`
	Files               map[string]baselineFile       `json:"files"`
	missing             []string
}

func buildBaseline(result *analysisResult) baselineData {
	baseline := baselineData{
		Exporter:            result.Exporter,
		FieldCount:          len(result.Fields),
		UnresolvedCount:     len(result.Unresolved),
		RendererMethodCount: len(result.RendererMethods),
		CtxSlotCount:        len(result.Slots),
		ServiceFields:       map[string]int{},
		ServiceMutators:     map[string]int{},
		Subpackages:         make(map[string]baselineSubpackage, len(result.Subpackages)),
		Files:               make(map[string]baselineFile, len(result.Files)),
	}
	for _, service := range result.Services {
		baseline.ServiceFields[service.Slot] = service.Fields
		baseline.ServiceMutators[service.Slot] = len(service.Packages)
	}
	for _, subpackageItem := range result.Subpackages {
		baseline.Subpackages[subpackageItem.Name] = baselineSubpackage{
			FieldsReached: len(subpackageItem.FieldsReached),
		}
	}
	for _, file := range result.Files {
		baseline.Files[file.File] = baselineFile{
			FieldsRead: file.FieldsRead, FieldsWritten: file.FieldsWritten,
		}
	}
	return baseline
}

func writeBaselineFile(result *analysisResult, path string) error {
	data, err := json.MarshalIndent(buildBaseline(result), "", "  ")
	if err != nil {
		return fmt.Errorf("encode baseline: %w", err)
	}
	if err := writeOutput(path, append(data, '\n')); err != nil {
		return err
	}
	return nil
}

func readBaseline(path string) (baselineData, error) {
	var baseline baselineData
	content, err := os.ReadFile(path)
	if err != nil {
		return baseline, fmt.Errorf("read baseline (run tools/typst_fields --write-baseline): %w", err)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(content, &keys); err != nil {
		return baseline, fmt.Errorf("parse baseline %s: %w", path, err)
	}
	if err := json.Unmarshal(content, &baseline); err != nil {
		return baseline, fmt.Errorf("parse baseline %s: %w", path, err)
	}
	for _, key := range []string{"renderer_method_count", "ctx_slot_count", "service_fields", "service_mutators", "subpackages"} {
		if _, ok := keys[key]; !ok {
			baseline.missing = append(baseline.missing, key)
		}
	}
	return baseline, nil
}

func checkRatchet(result *analysisResult, path string) error {
	baseline, err := readBaseline(path)
	if err != nil {
		return err
	}
	if len(baseline.missing) > 0 {
		return fmt.Errorf("baseline %s is missing %s: run tools/typst_fields --write-baseline",
			path, strings.Join(baseline.missing, ", "))
	}
	if envViolations := envRuleViolations(result); len(envViolations) > 0 {
		return fmt.Errorf("host env rule violation in %s:\n  %s", path, strings.Join(envViolations, "\n  "))
	}
	var growth []string
	if baseline.Exporter != "" && baseline.Exporter != result.Exporter {
		growth = append(growth, fmt.Sprintf("exporter changed: %s -> %s", baseline.Exporter, result.Exporter))
	}
	if len(result.Fields) > baseline.FieldCount {
		growth = append(growth, fmt.Sprintf("exporter %s field count grew: %d -> %d",
			result.Exporter, baseline.FieldCount, len(result.Fields)))
	}
	if len(result.Unresolved) > baseline.UnresolvedCount {
		growth = append(growth, fmt.Sprintf("unresolved receivers grew: %d -> %d",
			baseline.UnresolvedCount, len(result.Unresolved)))
	}
	if len(result.RendererMethods) > baseline.RendererMethodCount {
		growth = append(growth, fmt.Sprintf("renderer method count grew: %d -> %d",
			baseline.RendererMethodCount, len(result.RendererMethods)))
	}
	if len(result.Slots) > baseline.CtxSlotCount {
		growth = append(growth, fmt.Sprintf("Ctx slot count grew: %d -> %d", baseline.CtxSlotCount, len(result.Slots)))
	}
	growth = append(growth, serviceGrowth(result, baseline)...)
	growth = append(growth, fileGrowth(result, baseline)...)
	growth = append(growth, subpackageGrowth(result, baseline)...)
	if len(growth) > 0 {
		return fmt.Errorf("field growth over %s:\n  %s", path, strings.Join(growth, "\n  "))
	}
	return nil
}

func envRuleViolations(result *analysisResult) []string {
	var violations []string
	for _, method := range result.RendererMethods {
		if method.HasEnvParam || !method.EnvReached {
			continue
		}
		pathNames := strings.Join(method.EnvPath, " -> ")
		if pathNames == "" {
			pathNames = method.Name
		}
		violations = append(violations, fmt.Sprintf(
			"Renderer method %s reaches exporter field env without an env parameter (path: %s)", method.Name, pathNames))
	}
	return violations
}

func fileGrowth(result *analysisResult, baseline baselineData) []string {
	var growth []string
	for _, file := range result.Files {
		previous := baseline.Files[file.File]
		if file.FieldsRead > previous.FieldsRead {
			growth = append(growth, fmt.Sprintf("%s fields_read grew: %d -> %d",
				file.File, previous.FieldsRead, file.FieldsRead))
		}
		if file.FieldsWritten > previous.FieldsWritten {
			growth = append(growth, fmt.Sprintf("%s fields_written grew: %d -> %d",
				file.File, previous.FieldsWritten, file.FieldsWritten))
		}
	}
	return growth
}

func subpackageGrowth(result *analysisResult, baseline baselineData) []string {
	var growth []string
	for _, subpackageItem := range result.Subpackages {
		previous, ok := baseline.Subpackages[subpackageItem.Name]
		if !ok {
			growth = append(growth, fmt.Sprintf("new sub-package %s: run --write-baseline after review",
				subpackageItem.Name))
			continue
		}
		if len(subpackageItem.FieldsReached) > previous.FieldsReached {
			growth = append(growth, fmt.Sprintf("sub-package %s fields_reached grew: %d -> %d",
				subpackageItem.Name, previous.FieldsReached, len(subpackageItem.FieldsReached)))
		}
	}
	return growth
}

// serviceGrowth reports a service that is new, whose struct gained fields, or that more packages mutate.
func serviceGrowth(result *analysisResult, baseline baselineData) []string {
	var growth []string
	for _, service := range result.Services {
		fields, known := baseline.ServiceFields[service.Slot]
		if !known {
			growth = append(growth, fmt.Sprintf("new service %s (%d fields): run --write-baseline after review",
				service.Slot, service.Fields))
		} else if service.Fields > fields {
			growth = append(growth, fmt.Sprintf("service %s field count grew: %d -> %d", service.Slot, fields, service.Fields))
		}
		packages, known := baseline.ServiceMutators[service.Slot]
		if !known {
			growth = append(growth, fmt.Sprintf("new service %s mutated by %d packages: %s",
				service.Slot, len(service.Packages), strings.Join(service.Packages, ", ")))
		} else if len(service.Packages) > packages {
			growth = append(growth, fmt.Sprintf("service %s mutator packages grew: %d -> %d (%s)",
				service.Slot, packages, len(service.Packages), strings.Join(service.Packages, ", ")))
		}
	}
	return growth
}
