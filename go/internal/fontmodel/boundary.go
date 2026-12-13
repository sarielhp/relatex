package fontmodel

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/schema"
	"github.com/sarielhp/relatex/internal/stagefail"
)

var (
	loaded   = map[string]map[string]any{}
	loadLock sync.Mutex
)

// Load reads a JSON file under root once per path; owner names the reader in a failure.
func Load(owner, root string, parts ...string) (_ map[string]any, err error) {
	defer stagefail.Recover(&err)
	path := filepath.Join(append([]string{root}, parts...)...)
	loadLock.Lock()
	defer loadLock.Unlock()
	if value, ok := loaded[path]; ok {
		return cloneObject(value), nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, schema.ContractError{Err: fmt.Errorf("%s: %w", owner, err)}
	}
	defer func() { _ = file.Close() }()
	value, err := canonjson.Decode(file)
	if err != nil {
		return nil, schema.ContractError{Err: fmt.Errorf("%s: %w", owner, err)}
	}
	loaded[path] = toMap(value)
	return cloneObject(loaded[path]), nil
}

// WriteFiles is SourceFonts.write_files!: every linked font file of the document written to directory/fonts/.
func WriteFiles(document map[string]any, directory string) (err error) {
	defer stagefail.Recover(&err)
	fonts, _ := document["fonts"].(map[string]any)
	rawItems, _ := fonts["items"].([]any)
	var files []LinkedFont
	for _, value := range rawItems {
		file, linked := toMap(value)["file"].(map[string]any)
		if !linked {
			continue
		}
		sha, _ := file["sha256"].(string)
		files = append(files, LinkedFont{
			Name:   reqString(file, "name"),
			Source: reqString(file, "source"),
			SHA256: sha,
		})
	}
	if writeErr := WriteLinkedFiles(files, directory); writeErr != nil {
		return stagefail.Failure{Message: writeErr.Error()}
	}
	return nil
}

func items(document map[string]any) []any {
	fonts, _ := document["fonts"].(map[string]any)
	list, _ := fonts["items"].([]any)
	return list
}

// ForStyle is the legacy HTML adapter and raises the stage's existing lookup refusals.
func ForStyle(document, style map[string]any) map[string]any {
	return lookupFont(document, reqKey(style, "font_name"))
}

// LookupFont reads the font record matching the style's font name.
func LookupFont(document, style map[string]any) (_ map[string]any, err error) {
	defer stagefail.Recover(&err)
	return lookupFont(document, reqKey(style, "font_name")), nil
}

func lookupFont(document map[string]any, name any) map[string]any {
	return cloneObject(findFont(document, name))
}

// FamilyForStyle reads the CSS font names and generic family for a style.
func FamilyForStyle(document, style map[string]any) (_ *FontFamily, err error) {
	defer stagefail.Recover(&err)
	font := findFont(document, reqKey(style, "font_name"))
	if font == nil {
		return nil, nil
	}
	family := &FontFamily{Names: []string{}}
	if linked, ok := font["css_family"].(string); ok {
		family.Names = append(family.Names, linked)
	}
	names, ok := font["families"].([]any)
	if !ok {
		return nil, missingField("families")
	}
	for _, value := range names {
		if name, isString := value.(string); isString {
			family.Names = append(family.Names, name)
		}
	}
	family.Generic, ok = font["generic"].(string)
	if !ok {
		return nil, missingField("generic")
	}
	return family, nil
}

func findFont(document map[string]any, name any) map[string]any {
	for _, value := range items(document) {
		font := toMap(value)
		if canonjson.Equal(reqKey(font, "font_name"), name) {
			return font
		}
	}
	return nil
}

// Validate checks the document fonts against their schema and the styled text that uses them.
// root is the repository root, where schemas/source-fonts.schema.json is read.
func Validate(document map[string]any, root string) (err error) {
	defer stagefail.Recover(&err)
	fonts := document["fonts"]
	if fonts == nil || fonts == false {
		return nil
	}
	contract, err := Load("fontmodel", root, "schemas", "source-fonts.schema.json")
	if err != nil {
		return err
	}
	if err = schema.Check(fonts, contract, "$"); err != nil {
		return err
	}
	items := decodeFontItems(reqList(toMap(fonts), "items"))
	names, err := styledFontNames(document)
	if err != nil {
		return err
	}
	if err = ValidateItems(items, names); err != nil {
		return stagefail.Failure{Message: err.Error()}
	}
	return nil
}

func decodeFontItems(rawItems []any) []FontItem {
	items := make([]FontItem, len(rawItems))
	for i, value := range rawItems {
		font := toMap(value)
		item := FontItem{FontName: reqString(font, "font_name")}
		item.CSSFamily, _ = font["css_family"].(string)
		item.Generic, _ = font["generic"].(string)
		if rawFamilies, ok := font["families"].([]any); ok {
			item.Families = make([]string, 0, len(rawFamilies))
			for _, name := range rawFamilies {
				if text, ok := name.(string); ok {
					item.Families = append(item.Families, text)
				}
			}
		}
		if file, linked := font["file"].(map[string]any); linked {
			source, _ := file["source"].(string)
			item.File = &LinkedFont{
				Name:   reqString(file, "name"),
				Source: source,
				SHA256: reqString(file, "sha256"),
			}
		}
		items[i] = item
	}
	return items
}

func reqKey(m map[string]any, key string) any {
	val, ok := m[key]
	if !ok {
		stagefail.LookupFail(key)
	}
	return val
}

func toMap(v any) map[string]any {
	m, ok := v.(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", v)
	}
	return m
}

func toList(v any) []any {
	l, ok := v.([]any)
	if !ok {
		stagefail.Fail("expected an array, got %T", v)
	}
	return l
}

func toString(v any) string {
	s, ok := v.(string)
	if !ok {
		stagefail.Fail("expected a string, got %T", v)
	}
	return s
}

func reqMap(m map[string]any, k string) map[string]any { return toMap(reqKey(m, k)) }
func reqList(m map[string]any, k string) []any         { return toList(reqKey(m, k)) }
func reqString(m map[string]any, k string) string      { return toString(reqKey(m, k)) }

// cloneObject copies a JSON object before returning it from borrowed or cached input.
func cloneObject(fields map[string]any) map[string]any {
	if fields == nil {
		return nil
	}
	result := make(map[string]any, len(fields))
	for name, value := range fields {
		result[name] = CloneValue(value)
	}
	return result
}

// CloneValue copies the maps, slices, and arrays in a font record, including typed containers.
func CloneValue(value any) any {
	if value == nil {
		return nil
	}
	return cloneValue(reflect.ValueOf(value)).Interface()
}

func cloneValue(value reflect.Value) reflect.Value {
	switch value.Kind() {
	case reflect.Interface:
		if !value.IsNil() {
			return cloneValue(value.Elem())
		}
	case reflect.Array:
		out := reflect.New(value.Type()).Elem()
		for i := range value.Len() {
			out.Index(i).Set(cloneValue(value.Index(i)))
		}
		return out
	case reflect.Slice:
		if value.IsNil() {
			return value
		}
		out := reflect.MakeSlice(value.Type(), value.Len(), value.Len())
		for i := range value.Len() {
			out.Index(i).Set(cloneValue(value.Index(i)))
		}
		return out
	case reflect.Map:
		if value.IsNil() {
			return value
		}
		out := reflect.MakeMapWithSize(value.Type(), value.Len())
		for entries := value.MapRange(); entries.Next(); {
			out.SetMapIndex(entries.Key(), cloneValue(entries.Value()))
		}
		return out
	}
	return value
}
