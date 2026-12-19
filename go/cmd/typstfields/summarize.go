package main

import (
	"maps"
	"slices"
	"sort"
	"strings"
)

type fileSummary struct {
	File          string
	Functions     int
	FieldsRead    int
	FieldsWritten int
}

type analysisResult struct {
	Exporter        string
	Fields          []string
	Functions       []*functionInfo
	Files           []fileSummary
	Units           []unitSummary
	Unresolved      []string
	RendererMethods []hostMethodSummary
	Subpackages     []subpackageSummary
	Slots           []slotInfo
	Services        []serviceInfo
}

type fileAccumulator struct {
	functions int
	reads     map[string]bool
	writes    map[string]bool
}

func summarize(pkg *packageData, config map[string][]string) *analysisResult {
	unresolved := make([]string, len(pkg.unresolved))
	copy(unresolved, pkg.unresolved)
	sort.Strings(unresolved)
	return &analysisResult{
		Exporter:   pkg.exporter,
		Fields:     sortedKeys(pkg.fields),
		Functions:  sortedFunctions(pkg.all),
		Files:      summarizeFiles(pkg),
		Units:      buildUnits(pkg, config),
		Unresolved: unresolved,
	}
}

func sortedFunctions(all map[string]*functionInfo) []*functionInfo {
	functions := slices.Collect(maps.Values(all))
	slices.SortFunc(functions, compareFunctions)
	return functions
}

func compareFunctions(left, right *functionInfo) int {
	if left.File != right.File {
		return strings.Compare(left.File, right.File)
	}
	return strings.Compare(left.Name, right.Name)
}

func summarizeFiles(pkg *packageData) []fileSummary {
	accumulators := map[string]*fileAccumulator{}
	names := append([]string(nil), pkg.fileNames...)
	sort.Strings(names)
	for _, name := range names {
		accumulators[name] = &fileAccumulator{reads: map[string]bool{}, writes: map[string]bool{}}
	}
	for _, info := range pkg.all {
		acc := accumulators[info.File]
		if acc == nil {
			acc = &fileAccumulator{reads: map[string]bool{}, writes: map[string]bool{}}
			accumulators[info.File] = acc
			names = append(names, info.File)
		}
		acc.functions++
		// The service fields (ctx, env) are how a file reaches core, not exporter state: they are never counted.
		for field := range info.Reads {
			acc.reads[field] = !serviceFields[field]
		}
		for field := range info.Writes {
			acc.writes[field] = !serviceFields[field]
		}
	}
	sort.Strings(names)
	files := make([]fileSummary, 0, len(names))
	for _, name := range names {
		acc := accumulators[name]
		files = append(files, fileSummary{
			File: name, Functions: acc.functions,
			FieldsRead: countTrue(acc.reads), FieldsWritten: countTrue(acc.writes),
		})
	}
	return files
}

func sortedStrings(set map[string]bool) []string {
	items := make([]string, 0, len(set))
	for item := range set {
		items = append(items, item)
	}
	sort.Strings(items)
	return items
}

// countTrue is the number of keys set to true.
func countTrue(set map[string]bool) int {
	count := 0
	for _, on := range set {
		if on {
			count++
		}
	}
	return count
}
