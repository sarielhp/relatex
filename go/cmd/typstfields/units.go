package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

type unitSummary struct {
	Name          string
	Files         []string
	Functions     int
	Lines         int
	FieldsRead    int
	FieldsWritten int
	Owned         []string
	SharedRead    []string
	SharedWritten []string
	CallsOut      []string
	CalledFrom    map[string]int
	UsesOut       []identifierUse
	UsedBy        []usedByEntry
	PortClass     string
}

// identifierUse is a package-level identifier of another unit that this unit uses, with its declaring unit.
type identifierUse struct {
	Name string `json:"name"`
	Unit string `json:"unit"`
}

// usedByEntry is another unit's use of one of this unit's package-level identifiers; Callers are the use sites.
type usedByEntry struct {
	Name    string   `json:"name"`
	Unit    string   `json:"unit"`
	Callers []string `json:"callers"`
}

type unitUses struct {
	out []identifierUse
	by  []usedByEntry
}

// useRecord joins one package-level name, its declaring unit and one using unit, with the use sites.
type useRecord struct {
	Name     string
	DeclUnit string
	UseUnit  string
	Callers  map[string]bool
}

type unitAccumulator struct {
	summary   unitSummary
	functions []*functionInfo
	reads     map[string]bool
	writes    map[string]bool
}

func loadUnits(path, sourceDir string, fileNames []string) (map[string][]string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read units config %s: %w", path, err)
	}
	var raw struct {
		Units map[string][]string `json:"units"`
	}
	if err := json.Unmarshal(content, &raw); err != nil {
		return nil, fmt.Errorf("parse units config %s: %w", path, err)
	}
	known := map[string]bool{}
	for _, name := range fileNames {
		known[name] = true
	}
	unitOf := map[string]string{}
	for _, unit := range sortedKeys(raw.Units) {
		for _, file := range raw.Units[unit] {
			if err := checkUnitFile(file, unit, unitOf, known, sourceDir); err != nil {
				return nil, err
			}
			unitOf[file] = unit
		}
	}
	for _, file := range fileNames {
		if unitOf[file] == "" {
			return nil, fmt.Errorf("file %s is in no unit", file)
		}
	}
	return raw.Units, nil
}

// checkUnitFile refuses a file listed twice, in two units, or that is not one of the package's non-test sources.
func checkUnitFile(file, unit string, unitOf map[string]string, known map[string]bool, sourceDir string) error {
	if previous, ok := unitOf[file]; ok {
		if previous == unit {
			return fmt.Errorf("file %s is listed twice in unit %s", file, unit)
		}
		return fmt.Errorf("file %s is in two units: %s and %s", file, previous, unit)
	}
	if known[file] {
		return nil
	}
	if _, statErr := os.Stat(filepath.Join(sourceDir, file)); statErr == nil {
		return fmt.Errorf("file %s listed in unit %s is not a non-test Go source", file, unit)
	}
	return fmt.Errorf("file %s listed in unit %s does not exist", file, unit)
}

func buildUnits(pkg *packageData, config map[string][]string) []unitSummary {
	fileUnit := map[string]string{}
	accumulators := map[string]*unitAccumulator{}
	for _, unit := range sortedKeys(config) {
		acc := &unitAccumulator{
			summary: unitSummary{Name: unit, Files: append([]string(nil), config[unit]...), CalledFrom: map[string]int{}},
			reads:   map[string]bool{}, writes: map[string]bool{},
		}
		sort.Strings(acc.summary.Files)
		for _, file := range acc.summary.Files {
			fileUnit[file] = unit
			acc.summary.Lines += pkg.fileLines[file]
		}
		accumulators[unit] = acc
	}
	for _, name := range sortedKeys(pkg.all) {
		info := pkg.all[name]
		acc := accumulators[fileUnit[info.File]]
		if acc == nil {
			continue
		}
		acc.summary.Functions++
		acc.functions = append(acc.functions, info)
		for field := range info.Reads {
			acc.reads[field] = true
		}
		for field := range info.Writes {
			acc.writes[field] = true
		}
	}
	unitTouches := globalUnitTouches(accumulators)
	unitUses := buildUnitUses(accumulators, fileUnit, pkg)
	units := make([]unitSummary, 0, len(accumulators))
	for _, name := range sortedKeys(accumulators) {
		acc := accumulators[name]
		fillUnitFields(&acc.summary, acc.reads, acc.writes, unitTouches)
		acc.summary.CallsOut = unitCallsOut(acc, fileUnit, pkg)
		acc.summary.UsesOut = unitUses[name].out
		acc.summary.UsedBy = unitUses[name].by
		acc.summary.PortClass = unitPortClass(&acc.summary)
		units = append(units, acc.summary)
	}
	fillCalledFrom(units, fileUnit, pkg)
	sort.Slice(units, func(i, j int) bool {
		if len(units[i].SharedWritten) != len(units[j].SharedWritten) {
			return len(units[i].SharedWritten) < len(units[j].SharedWritten)
		}
		if len(units[i].SharedRead) != len(units[j].SharedRead) {
			return len(units[i].SharedRead) < len(units[j].SharedRead)
		}
		return units[i].Name < units[j].Name
	})
	return units
}

func globalUnitTouches(accumulators map[string]*unitAccumulator) map[string]int {
	counts := map[string]int{}
	for _, acc := range accumulators {
		touched := map[string]bool{}
		for field := range acc.reads {
			touched[field] = true
		}
		for field := range acc.writes {
			touched[field] = true
		}
		for field := range touched {
			counts[field]++
		}
	}
	return counts
}

// serviceFields are the exporter fields that hold core services (decision 204): ctx is the Ctx a construct is given,
// env the nesting it gets by value (a ported construct changes its own copy and passes it to the host instead of
// setting and restoring the field). A unit using them shares no exporter state and they never keep it from porting.
var serviceFields = map[string]bool{"ctx": true, "env": true}

func fillUnitFields(summary *unitSummary, reads, writes map[string]bool, touches map[string]int) {
	summary.FieldsRead = len(reads)
	summary.FieldsWritten = len(writes)
	owned, sharedRead, sharedWritten := []string{}, []string{}, []string{}
	for _, field := range sortedKeys(reads) {
		switch {
		case serviceFields[field]:
		case touches[field] == 1:
			owned = append(owned, field)
		case !writes[field]:
			sharedRead = append(sharedRead, field)
		}
	}
	for _, field := range sortedKeys(writes) {
		if serviceFields[field] {
			continue
		}
		if touches[field] == 1 {
			if !reads[field] {
				owned = append(owned, field)
			}
			continue
		}
		sharedWritten = append(sharedWritten, field)
	}
	sort.Strings(owned)
	summary.Owned = owned
	summary.SharedRead = sharedRead
	summary.SharedWritten = sharedWritten
}

func unitCallsOut(acc *unitAccumulator, fileUnit map[string]string, pkg *packageData) []string {
	calls := map[string]bool{}
	reached := pkg.serviceReached()
	for _, info := range acc.functions {
		for callee := range info.Calls {
			target := pkg.all[callee]
			if target == nil || target.Receiver != pkg.exporter || reached[callee] {
				continue
			}
			if fileUnit[target.File] != acc.summary.Name {
				calls[callee] = true
			}
		}
	}
	return sortedKeys(calls)
}

// hostReceiver is the type behind core.Renderer (hostbridge.go): the exporter methods it calls are reached by a construct
// through ctx.Renderer(), so a call to one of them never keeps a unit from porting (decision 204).
const hostReceiver = "driver"

// ctxAccessors are the exporter methods core.Ctx replaces with its own accessors over the document's facts
// (core/docfacts.go): a moved construct calls ctx.Node, ctx.Walk, ctx.SortedIDs, ctx.LabelNumber and ctx.ChildNodes
// instead.
var ctxAccessors = []string{"node", "walk", "sortedIDs", "labelNumber", "nodesOf", "rawDocument"}

// serviceReached is the exporter methods a construct reaches through its Ctx: the core accessors and every exporter
// method the host bridge calls.
func (pkg *packageData) serviceReached() map[string]bool {
	reached := map[string]bool{}
	for _, name := range ctxAccessors {
		reached[pkg.exporter+"."+name] = true
	}
	for _, info := range pkg.all {
		if info.Receiver != hostReceiver {
			continue
		}
		for callee := range info.Calls {
			if target := pkg.all[callee]; target != nil && target.Receiver == pkg.exporter {
				reached[callee] = true
			}
		}
	}
	return reached
}

// shimUnit names the unit of one-line wrappers that keep the exporter's old names for a moved package (decision 204):
// a use of a wrapper is rewired to the package, so it does not keep a unit from porting.
const shimUnit = "shims"

// unitPortClass: a unit ports to its own sub-package only when it writes no shared field, reads at most five,
// calls no other unit's exporter method and uses no other unit's package-level identifier except the shims.
func unitPortClass(summary *unitSummary) string {
	if len(summary.SharedWritten) == 0 && len(summary.SharedRead) <= 5 &&
		len(summary.CallsOut) == 0 && blockingUses(summary.UsesOut) == 0 {
		return "ember"
	}
	return "split-or-claude"
}

// blockingUses counts the uses of other units' identifiers that are not shims.
func blockingUses(uses []identifierUse) int {
	count := 0
	for _, use := range uses {
		if use.Unit != shimUnit {
			count++
		}
	}
	return count
}

func buildUnitUses(accumulators map[string]*unitAccumulator, fileUnit map[string]string, pkg *packageData) map[string]unitUses {
	records := map[[3]string]*useRecord{}
	for _, name := range sortedKeys(accumulators) {
		for _, info := range accumulators[name].functions {
			for _, key := range sortedKeys(info.Uses) {
				addUseRecord(records, key, pkg.declFiles[key], info.File+":"+info.Name, name, fileUnit)
			}
		}
	}
	for _, use := range pkg.fileUses {
		addUseRecord(records, use.Name, pkg.declFiles[use.Name], use.Caller, fileUnit[use.File], fileUnit)
	}
	uses := map[string]unitUses{}
	for _, key := range sortedRecordKeys(records) {
		record := records[key]
		out := uses[record.UseUnit]
		out.out = append(out.out, identifierUse{Name: record.Name, Unit: record.DeclUnit})
		uses[record.UseUnit] = out
		by := uses[record.DeclUnit]
		by.by = append(by.by, usedByEntry{
			Name: record.Name, Unit: record.UseUnit, Callers: sortedKeys(record.Callers),
		})
		uses[record.DeclUnit] = by
	}
	for _, unit := range sortedKeys(uses) {
		sorted := uses[unit]
		sort.Slice(sorted.out, func(i, j int) bool { return lessIdentifierUse(sorted.out[i], sorted.out[j]) })
		sort.Slice(sorted.by, func(i, j int) bool { return lessUsedBy(sorted.by[i], sorted.by[j]) })
		uses[unit] = sorted
	}
	return uses
}

func addUseRecord(records map[[3]string]*useRecord, name, declFile, caller, useUnit string, fileUnit map[string]string) {
	if declFile == "" || useUnit == "" {
		return
	}
	declUnit := fileUnit[declFile]
	if declUnit == "" || declUnit == useUnit {
		return
	}
	key := [3]string{name, declUnit, useUnit}
	record := records[key]
	if record == nil {
		record = &useRecord{Name: name, DeclUnit: declUnit, UseUnit: useUnit, Callers: map[string]bool{}}
		records[key] = record
	}
	record.Callers[caller] = true
}

func sortedRecordKeys(records map[[3]string]*useRecord) [][3]string {
	keys := make([][3]string, 0, len(records))
	for key := range records {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		for index := range keys[i] {
			if keys[i][index] != keys[j][index] {
				return keys[i][index] < keys[j][index]
			}
		}
		return false
	})
	return keys
}

func lessIdentifierUse(left, right identifierUse) bool {
	if left.Name != right.Name {
		return left.Name < right.Name
	}
	return left.Unit < right.Unit
}

func lessUsedBy(left, right usedByEntry) bool {
	if left.Name != right.Name {
		return left.Name < right.Name
	}
	return left.Unit < right.Unit
}

func fillCalledFrom(units []unitSummary, fileUnit map[string]string, pkg *packageData) {
	byName := map[string]*unitSummary{}
	for index := range units {
		byName[units[index].Name] = &units[index]
	}
	for name := range pkg.all {
		caller := pkg.all[name]
		callerUnit := fileUnit[caller.File]
		for callee := range caller.Calls {
			target := pkg.all[callee]
			if target == nil || target.Receiver != pkg.exporter {
				continue
			}
			targetUnit := fileUnit[target.File]
			if targetUnit == callerUnit {
				continue
			}
			if summary := byName[targetUnit]; summary != nil {
				summary.CalledFrom[callerUnit]++
			}
		}
	}
}
