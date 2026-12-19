package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type functionJSON struct {
	File     string   `json:"file"`
	Name     string   `json:"name"`
	Reads    []string `json:"reads"`
	Writes   []string `json:"writes"`
	Calls    []string `json:"calls"`
	CalledBy []string `json:"called_by"`
}

type fileJSON struct {
	File          string `json:"file"`
	Functions     int    `json:"functions"`
	FieldsRead    int    `json:"fields_read"`
	FieldsWritten int    `json:"fields_written"`
}

type unitJSON struct {
	Name          string          `json:"name"`
	Files         []string        `json:"files"`
	Functions     int             `json:"functions"`
	Lines         int             `json:"lines"`
	FieldsRead    int             `json:"fields_read"`
	FieldsWritten int             `json:"fields_written"`
	Owned         []string        `json:"owned"`
	SharedRead    []string        `json:"shared_read"`
	SharedWritten []string        `json:"shared_written"`
	CallsOut      []string        `json:"calls_out"`
	CallsOutCount int             `json:"calls_out_count"`
	CalledFrom    map[string]int  `json:"called_from"`
	UsesOut       []identifierUse `json:"uses_out"`
	UsesOutCount  int             `json:"uses_out_count"`
	UsedBy        []usedByEntry   `json:"used_by"`
	UsedByCount   int             `json:"used_by_count"`
	PortClass     string          `json:"port_class"`
}

type rendererMethodJSON struct {
	Name          string   `json:"name"`
	FieldsReached []string `json:"fields_reached"`
	WritesReached []string `json:"writes_reached"`
}

type subpackageJSON struct {
	Name                string   `json:"name"`
	RendererMethodsUsed []string `json:"renderer_methods_used"`
	FieldsReached       []string `json:"fields_reached"`
}

type slotJSON struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Service bool   `json:"service"`
	Fields  int    `json:"fields"`
}

type serviceJSON struct {
	Slot            string   `json:"slot"`
	Type            string   `json:"type"`
	Fields          int      `json:"fields"`
	MutatingMethods []string `json:"mutating_methods"`
	MutatorPackages []string `json:"mutator_packages"`
}

type reportJSON struct {
	Exporter        string               `json:"exporter"`
	Fields          []string             `json:"fields"`
	Functions       []functionJSON       `json:"functions"`
	Files           []fileJSON           `json:"files"`
	Unresolved      []string             `json:"unresolved"`
	Units           []unitJSON           `json:"units"`
	RendererMethods []rendererMethodJSON `json:"renderer_methods"`
	Subpackages     []subpackageJSON     `json:"subpackages"`
	Slots           []slotJSON           `json:"ctx_slots"`
	Services        []serviceJSON        `json:"services"`
}

func writeReports(result *analysisResult, jsonPath, mdPath string) error {
	data, err := json.MarshalIndent(buildReportJSON(result), "", "  ")
	if err != nil {
		return fmt.Errorf("encode JSON report: %w", err)
	}
	if err := writeOutput(jsonPath, append(data, '\n')); err != nil {
		return err
	}
	if err := writeOutput(mdPath, []byte(renderMarkdown(result))); err != nil {
		return err
	}
	return nil
}

func writeOutput(path string, content []byte) error {
	if directory := filepath.Dir(path); directory != "." {
		if err := os.MkdirAll(directory, 0o755); err != nil {
			return fmt.Errorf("create %s: %w", directory, err)
		}
	}
	if err := os.WriteFile(path, content, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

func buildReportJSON(result *analysisResult) reportJSON {
	report := reportJSON{
		Exporter:        result.Exporter,
		Fields:          copyStrings(result.Fields),
		Unresolved:      copyStrings(result.Unresolved),
		RendererMethods: make([]rendererMethodJSON, 0, len(result.RendererMethods)),
		Subpackages:     make([]subpackageJSON, 0, len(result.Subpackages)),
	}
	for _, method := range result.RendererMethods {
		report.RendererMethods = append(report.RendererMethods, rendererMethodJSON{
			Name:          method.Name,
			FieldsReached: copyStrings(method.FieldsReached),
			WritesReached: copyStrings(method.WritesReached),
		})
	}
	for _, subpackageItem := range result.Subpackages {
		report.Subpackages = append(report.Subpackages, subpackageJSON{
			Name:                subpackageItem.Name,
			RendererMethodsUsed: copyStrings(subpackageItem.RendererMethodsUsed),
			FieldsReached:       copyStrings(subpackageItem.FieldsReached),
		})
	}
	for _, slot := range result.Slots {
		report.Slots = append(report.Slots, slotJSON(slot))
	}
	for _, service := range result.Services {
		report.Services = append(report.Services, serviceJSON{
			Slot: service.Slot, Type: service.Type, Fields: service.Fields,
			MutatingMethods: copyStrings(service.Mutating), MutatorPackages: copyStrings(service.Packages),
		})
	}
	for _, info := range result.Functions {
		report.Functions = append(report.Functions, functionJSON{
			File: info.File, Name: info.Name,
			Reads: sortedStrings(info.Reads), Writes: sortedStrings(info.Writes),
			Calls: sortedStrings(info.Calls), CalledBy: sortedStrings(info.CalledBy),
		})
	}
	for _, file := range result.Files {
		report.Files = append(report.Files, fileJSON(file))
	}
	for _, unit := range result.Units {
		report.Units = append(report.Units, unitJSON{
			Name: unit.Name, Files: copyStrings(unit.Files),
			Functions: unit.Functions, Lines: unit.Lines,
			FieldsRead: unit.FieldsRead, FieldsWritten: unit.FieldsWritten,
			Owned:         copyStrings(unit.Owned),
			SharedRead:    copyStrings(unit.SharedRead),
			SharedWritten: copyStrings(unit.SharedWritten),
			CallsOut:      copyStrings(unit.CallsOut), CallsOutCount: len(unit.CallsOut),
			CalledFrom: unit.CalledFrom,
			UsesOut:    copyUsesOut(unit.UsesOut), UsesOutCount: len(unit.UsesOut),
			UsedBy: copyUsedBy(unit.UsedBy), UsedByCount: len(unit.UsedBy),
			PortClass: unit.PortClass,
		})
	}
	return report
}

func copyStrings(items []string) []string {
	return append([]string{}, items...)
}

func copyUsesOut(items []identifierUse) []identifierUse {
	return append([]identifierUse{}, items...)
}

func copyUsedBy(items []usedByEntry) []usedByEntry {
	copied := make([]usedByEntry, 0, len(items))
	for _, item := range items {
		entry := item
		entry.Callers = append([]string{}, item.Callers...)
		copied = append(copied, entry)
	}
	return copied
}

func renderMarkdown(result *analysisResult) string {
	var builder strings.Builder
	builder.WriteString("# Typst writer field coupling map\n\n")
	builder.WriteString("Generated by `tools/typst_fields`; do not edit by hand.\n\n")
	fmt.Fprintf(&builder, "- Exporter: `%s` (%d fields)\n", result.Exporter, len(result.Fields))
	fmt.Fprintf(&builder, "- Functions and methods: %d\n", len(result.Functions))
	fmt.Fprintf(&builder, "- Files: %d\n", len(result.Files))
	fmt.Fprintf(&builder, "- Unresolved receivers: %d\n\n", len(result.Unresolved))
	builder.WriteString("Method names are `receiver.method`; plain names are package functions. A field is read where ")
	builder.WriteString("the function refers to it unless a mutating method call on it is classified as a write. A field ")
	builder.WriteString("is written by an assignment, increment/decrement, address taken, map/slice element assignment, ")
	builder.WriteString("a method call with a pointer receiver or on a pointer/map/slice field, a field bound to a local that ")
	builder.WriteString("is later written through, or a field passed to a function that may write it (not a read-only ")
	builder.WriteString("standard-library call).\n\n")
	builder.WriteString("## Exporter fields\n\n")
	builder.WriteString("`" + result.Exporter + "`: " + listCell(result.Fields) + "\n\n")
	builder.WriteString("## Fields per file\n\n")
	builder.WriteString("| File | Functions | Fields read | Fields written |\n")
	builder.WriteString("|---|---:|---:|---:|\n")
	for _, file := range result.Files {
		fmt.Fprintf(&builder, "| `%s` | %d | %d | %d |\n",
			file.File, file.Functions, file.FieldsRead, file.FieldsWritten)
	}
	builder.WriteString("\n## Renderer methods\n\n")
	builder.WriteString("The `core.Renderer` interface methods and the exporter fields their `driver` delegations reach ")
	builder.WriteString("through calls. Writes reached counts only fields written on the path.\n\n")
	builder.WriteString("| Renderer method | Fields reached | Writes reached |\n")
	builder.WriteString("|---|---:|---:|\n")
	for _, method := range result.RendererMethods {
		fmt.Fprintf(&builder, "| `%s` | %d | %d |\n",
			method.Name, len(method.FieldsReached), len(method.WritesReached))
	}
	writeServiceSections(&builder, result)
	builder.WriteString("\n## Sub-packages\n\n")
	builder.WriteString("Immediate sub-packages of the writer package, the `core.Renderer` methods each uses (including calls ")
	builder.WriteString("through `Ctx` forwarding methods), and the exporter fields those methods reach plus the fields ")
	builder.WriteString("of top-package Facts builders named for the sub-package. `core` is listed with no fields.\n\n")
	builder.WriteString("| Sub-package | Renderer methods used | Fields reached |\n")
	builder.WriteString("|---|---|---:|\n")
	for _, subpackageItem := range result.Subpackages {
		fmt.Fprintf(&builder, "| `%s` | %s | %d |\n",
			subpackageItem.Name, listCell(subpackageItem.RendererMethodsUsed), len(subpackageItem.FieldsReached))
	}
	builder.WriteString("\n## Units\n\n")
	builder.WriteString("Units are the file groups in `tools/typst_fields_units.json`, ordered by ascending ")
	builder.WriteString("shared-written count, shared-read count and name. `owned` fields are touched only by ")
	builder.WriteString("the unit; shared fields are also touched by another unit. A use out is a package-level ")
	builder.WriteString("identifier (function, type, var, const or non-exporter method) another unit declares; ")
	builder.WriteString("`used_by` lists the other units that use this unit's identifiers.\n\n")
	builder.WriteString("| Unit | Files | Lines | Read | Written | Owned | Shared read | Shared written | Calls out | Uses out | Used by | Port class |\n")
	builder.WriteString("|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---|\n")
	for _, unit := range result.Units {
		fmt.Fprintf(&builder, "| `%s` | %s | %d | %d | %d | %d | %d | %d | %d | %d | %d | %s |\n",
			unit.Name, listCell(unit.Files), unit.Lines, unit.FieldsRead, unit.FieldsWritten,
			len(unit.Owned), len(unit.SharedRead), len(unit.SharedWritten), len(unit.CallsOut),
			len(unit.UsesOut), len(unit.UsedBy), unit.PortClass)
	}
	for _, unit := range result.Units {
		fmt.Fprintf(&builder, "\n### `%s` (%s)\n\n", unit.Name, unit.PortClass)
		fmt.Fprintf(&builder, "- Shared read: %s\n", listCell(unit.SharedRead))
		fmt.Fprintf(&builder, "- Shared written: %s\n", listCell(unit.SharedWritten))
		fmt.Fprintf(&builder, "- Uses out: %s\n", usesOutCell(unit.UsesOut))
	}
	return builder.String()
}

func usesOutCell(items []identifierUse) string {
	if len(items) == 0 {
		return "-"
	}
	parts := make([]string, 0, len(items))
	for _, item := range items {
		parts = append(parts, fmt.Sprintf("%s (%s)", item.Name, item.Unit))
	}
	return strings.Join(parts, ", ")
}

func listCell(items []string) string {
	if len(items) == 0 {
		return "-"
	}
	return strings.Join(items, ", ")
}

// writeServiceSections writes the Ctx slots and the service mutators (decision 204, point 2 amendment).
func writeServiceSections(builder *strings.Builder, result *analysisResult) {
	fmt.Fprintf(builder, "\n## Ctx slots\n\n%d slots of `core.Ctx`. A slot whose type is a struct declared in package core ", len(result.Slots))
	builder.WriteString("is a service (its field count is ratcheted); interfaces, types of other packages and non-structs are not.\n\n")
	builder.WriteString("| Slot | Type | Service fields |\n|---|---|---:|\n")
	for _, slot := range result.Slots {
		fields := "not a service"
		if slot.Service {
			fields = strconv.Itoa(slot.Fields)
		}
		fmt.Fprintf(builder, "| `%s` | `%s` | %s |\n", slot.Name, slot.Type, fields)
	}
	builder.WriteString("\n## Service mutators\n\n")
	builder.WriteString("Per service, its pointer-receiver methods that assign a receiver field (directly or through another ")
	builder.WriteString("mutating method) and the packages that call one through the slot or write a field of it. ")
	fmt.Fprintf(builder, "Packages are named by their path below the writer directory, `%s` being the writer package itself. ", rootPackage)
	builder.WriteString("The scan is syntactic (`X.Slot.M(`, `X.Slot.field = `); a service reached through a local alias is missed.\n\n")
	builder.WriteString("| Service | Mutating methods | Packages |\n|---|---|---|\n")
	for _, service := range result.Services {
		fmt.Fprintf(builder, "| `%s` | %s | %d: %s |\n",
			service.Slot, listCell(service.Mutating), len(service.Packages), listCell(service.Packages))
	}
}
