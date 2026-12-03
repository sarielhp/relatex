package sourcefonts

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/fontbinding"
	"github.com/sarielhp/relatex/internal/fontmodel"
	"github.com/sarielhp/relatex/internal/fspath"
	"github.com/sarielhp/relatex/internal/stagefail"
)

func fail(format string, args ...any) { stagefail.Fail(format, args...) }

func typedProfile(root string) Profile {
	raw, err := fontmodel.Load("sourcefonts", root, "profiles", "font-families.json")
	if err != nil {
		panic(err)
	}
	prof := Profile{Generic: map[string]string{}, Families: map[string][]string{}}
	for k, v := range lookupMap(raw, "generic") {
		prof.Generic[k] = asString(v)
	}
	for k, v := range lookupMap(raw, "families") {
		list, ok := v.([]any)
		if !ok {
			stagefail.Fail("expected an array, got %T", v)
		}
		names := make([]string, len(list))
		for i, item := range list {
			names[i] = asString(item)
		}
		prof.Families[k] = names
	}
	limits := lookupMap(raw, "ship")
	maximum, _ := canonjson.AsNumber(lookupKey(limits, "maximum_bytes"))
	col := lookupKey(limits, "collections")
	prof.Ship = ShipLimits{MaximumBytes: maximum, Collections: col != nil && col != false}
	return prof
}

func merge(sources ...map[string]any) map[string]any {
	result := map[string]any{}
	for _, source := range sources {
		maps.Copy(result, source)
	}
	return result
}

// Capture is SourceFonts.new(pdf, document, font_sources:).capture: every font the text uses
// named, nil without styled text.
func Capture(pdf string, document map[string]any, fontSources []map[string]any, working, root string) (_ map[string]any, _ string) {
	sources := make(SourceRecords, len(fontSources))
	for i, row := range fontSources {
		sources[i] = sourceObservationOf(row)
	}
	fonts, directory := capture(pdf, document, sources, working, root)
	return fonts.Map(), directory
}

func capture(pdf string, document map[string]any, fontSources SourceRecords, working, root string) (_ *Report, directory string) {
	styles, err := fontmodel.ReadStyles(document)
	if err != nil {
		panic(err)
	}
	slices.SortStableFunc(styles, func(a, b fontmodel.FontStyle) int {
		return strings.Compare(styleName(a), styleName(b))
	})
	if len(styles) == 0 {
		return nil, ""
	}
	directory = filepath.Join(command.Scratch("source-fonts-"), "evidence")
	if _, statErr := os.Lstat(directory); statErr == nil {
		stagefail.Fail("Source font output must be new")
	}
	mkdir(directory)
	resolver := fontbinding.New([]map[string]any{})
	sourcesByName := make(map[string]SourceRecords)
	for _, source := range fontSources {
		if source.HasName {
			sourcesByName[source.Name] = append(sourcesByName[source.Name], source)
		}
	}
	tex := []string{}
	for _, style := range styles {
		name := styleName(style)
		observed := slices.ContainsFunc(sourcesByName[name], func(row sourceObservation) bool {
			return truthy(row.Filename)
		})
		if !observed && texFontName.MatchString(name) {
			tex = append(tex, name)
		}
	}
	resolver.PrefetchFonts(tex)
	list := make([]fontDescriptor, len(styles))
	for index, style := range styles {
		list[index] = describe(style, resolver, sourcesByName[style.Name], working, filepath.Join(directory, fmt.Sprintf("font-%d", index)), root)
	}
	absolute, _ := filepath.Abs(pdf)
	report := &Report{pdfSHA256: command.FileDigest(absolute), items: list}
	result := report.Map()
	if err = fontmodel.Validate(merge(document, map[string]any{"fonts": result}), root); err != nil {
		panic(err)
	}
	writeJSON(filepath.Join(directory, "fonts.json"), result)
	return report, directory
}

func styleName(style fontmodel.FontStyle) string {
	if style.NameError != nil {
		panic(style.NameError)
	}
	return style.Name
}

func describe(style fontmodel.FontStyle, resolver *fontbinding.Binding, fontSources SourceRecords, working, evidence, root string) fontDescriptor {
	mkdir(evidence)
	name := styleName(style)
	prof := typedProfile(root)
	if style.GenericError != nil {
		panic(style.GenericError)
	}
	generic := style.Generic
	if mapped, ok := prof.Generic[generic]; ok {
		generic = mapped
	} else {
		generic = "serif"
	}
	observed := SourceRecords{}
	tfmObserved := SourceRecords{}
	for _, row := range fontSources {
		if truthy(row.Filename) {
			observed = append(observed, row)
		} else if row.Parameters.value != nil {
			tfmObserved = append(tfmObserved, row)
		}
	}
	if len(observed) > 0 {
		return fileFont(name, generic, observed, working, evidence, prof)
	}
	binding := recordTeXBinding(resolver, name, evidence, tfmObserved)
	if style.FamilyError != nil {
		panic(style.FamilyError)
	}
	return fontDescriptor{
		name: name, origin: "tex", families: TeXFamilyNames(style.Family, typedProfile(root)), generic: generic,
		postScript: captureField(binding, "postscript_name"), postScripts: captureField(binding, "postscript_names"),
		scales: captureField(binding, "scales"),
	}
}

// TeXFamilies is the CSS families profiles/font-families.json names for an NFSS family.
func TeXFamilies(family, root string) []any { return texFamilies(family, root) }

func texFamilies(family, root string) []any {
	names := TeXFamilyNames(family, typedProfile(root))
	out := make([]any, len(names))
	for i, n := range names {
		out[i] = n
	}
	return out
}

func fileFont(name, generic string, observed SourceRecords, working, evidence string, prof Profile) fontDescriptor {
	paths := []string{}
	postscripts := []string{}
	for _, row := range observed {
		path := loaderPrefix.ReplaceAllString(asString(row.Filename), "")
		if !slices.Contains(paths, path) {
			paths = append(paths, path)
		}
		if psname, ok := row.PostScript.value.(string); ok && !slices.Contains(postscripts, psname) {
			postscripts = append(postscripts, psname)
		}
	}
	if len(paths) != 1 || len(postscripts) > 1 {
		stagefail.Fail("Conflicting observed font files for %s", name)
	}
	path := paths[0]
	if !filepath.IsAbs(path) && working != "" {
		path = filepath.Join(working, path)
	}
	path, err := fspath.Real(path)
	if err != nil {
		stagefail.Fail("%v", err)
	}
	path, _ = filepath.Abs(path)
	observedName := ""
	if len(postscripts) == 1 {
		observedName = postscripts[0]
	}
	font := OpenFont(path, observedName)
	postscript, ok := font.PostScriptName()
	if !ok {
		postscript = observedName
		if postscript == "" {
			postscript = name
		}
	}
	item := fontDescriptor{name: name, origin: "file", families: []string{font.Family()}, generic: generic,
		postScript: observedValue{value: postscript, present: true}}
	recordFileBinding(font, name, observed, evidence)
	if !ShipAllowed(font, prof.Ship) {
		return item
	}
	sha := font.SHA256()
	item.cssFamily = "ltd-" + sha[:16]
	spec := makeLinkedFontSpec(path, sha, font.Format, font.Size(), fspath.Slash)
	item.file = &spec
	return item
}

func truthy(value any) bool { return value != nil && value != false }

func recordTeXBinding(resolver *fontbinding.Binding, name, evidence string, observed SourceRecords) (binding map[string]any) {
	defer unbound(name, evidence, &binding)
	binding = resolver.Resolve(name, evidence)
	if len(observed) > 0 {
		rows := make([]any, 0, len(observed))
		for _, row := range observed {
			rows = append(rows, row.evidence(false))
		}
		binding = merge(binding, map[string]any{"observations": rows})
	}
	writeJSON(filepath.Join(evidence, "binding.json"), binding)
	return binding
}

func unbound(name, evidence string, binding *map[string]any) {
	recovered := recover()
	if recovered == nil {
		return
	}
	failure, ok := recovered.(stagefail.Failure)
	if !ok || failure.Lookup {
		panic(recovered)
	}
	writeJSON(filepath.Join(evidence, "unbound.json"), map[string]any{"font_name": name, "reason": failure.Message})
	*binding = nil
}

func recordFileBinding(font *Font, name string, observed SourceRecords, evidence string) {
	sha := font.SHA256()
	observations := []any{}
	for _, row := range observed {
		observations = append(observations, row.evidence(true))
	}
	var postscript any
	if value, ok := font.PostScriptName(); ok {
		postscript = value
	}
	binding := fileFontBinding(name, postscript, font.Path, sha, observations, fspath.Slash)
	writeJSON(filepath.Join(evidence, "binding.json"), binding)
	if spacing := wordSpacing(font, observations); spacing != nil {
		writeJSON(filepath.Join(evidence, "font.json"), map[string]any{"font_name": name, "spacing": spacing})
	}
}

// Map encodes the linked font file descriptor.
func (s LinkedFontSpec) Map() map[string]any {
	return map[string]any{"name": s.Name, "sha256": s.SHA256, "format": s.Format, "bytes": s.Bytes, "source": s.Source}
}

func fileFontBinding(name string, postscript any, path, sha string, observations []any, slash func(string) string) map[string]any {
	slashed := slash(path)
	return map[string]any{"format": "opentype", "font_name": name, "postscript_name": postscript, "full_source_path": slashed,
		"full_source_sha256": sha, "observations": observations, "dependencies": map[string]any{slashed: sha}}
}

func toF(value any) float64 {
	number, _ := canonjson.AsNumber(value)
	return number
}

func wordSpacing(font *Font, observations []any) map[string]any {
	typed := make([]SpacingObs, 0, len(observations))
	for _, value := range observations {
		row, ok := value.(map[string]any)
		if !ok {
			stagefail.Fail("expected an object, got %T", value)
		}
		parameters, _ := row["parameters"].(map[string]any)
		typed = append(typed, SpacingObs{
			SizeSP:      toF(row["size_sp"]),
			Quad:        toF(parameters["quad"]),
			Space:       toF(parameters["space"]),
			SpaceShrink: toF(parameters["space_shrink"]),
		})
	}
	ws := ComputeWordSpacing(font, typed)
	if ws == nil {
		return nil
	}
	spacing := map[string]any{
		"maximum_letter_kern_em": ws.MaximumLetterKernEm,
		"minimum_word_space_em":  ws.MinimumWordSpaceEm,
		"source":                 ws.Source,
	}
	if len(ws.MinimumWordSpaceByEm) > 0 {
		byEm := map[string]any{}
		for key, bound := range ws.MinimumWordSpaceByEm {
			byEm[key] = bound
		}
		spacing["minimum_word_space_by_size_em"] = byEm
	}
	return spacing
}

func lookupKey(m map[string]any, key string) any {
	val, ok := m[key]
	if !ok {
		stagefail.LookupFail(key)
	}
	return val
}

func asString(v any) string {
	s, ok := v.(string)
	if !ok {
		stagefail.Fail("expected a string, got %T", v)
	}
	return s
}

func lookupMap(m map[string]any, key string) map[string]any {
	v := lookupKey(m, key)
	out, ok := v.(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", v)
	}
	return out
}
