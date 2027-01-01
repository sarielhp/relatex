package cli

import (
	"archive/zip"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/authordir"
	"github.com/sarielhp/relatex/internal/ojson"
)

// describerSetting names the macros of the author's own that take a picture's description as an argument (decision 277).
const describerSetting = "description_macros"

const describerExpected = `an object of macro names, each with the number of its argument from 1 to 9, such as {"mypicture": 2}`

var describerName = regexp.MustCompile(`^\\?[A-Za-z@]+$`)

// validDescriptionMacros is the setting's rule: an object of macro names, each with the number of its argument, as the macro's own definition
// writes it (#2 is 2).
func validDescriptionMacros(value any) bool {
	macros, ok := value.(ojson.Object)
	if !ok {
		return false
	}
	for _, pair := range macros {
		argument, isNumber := pair.Value().(int64)
		if !describerName.MatchString(pair.Key()) || !isNumber || argument < 1 || argument > 9 {
			return false
		}
	}
	return true
}

// mostConfigBytes is more than any configuration takes; an archive may come from anyone.
const mostConfigBytes = 1 << 20

// archivedMacros is the setting of the paper's own configuration in a ZIP archive. The other settings there are left unread: whoever packed
// the archive says what its macros mean, not how relatex runs.
func archivedMacros(input string) ojson.Object {
	if !strings.EqualFold(filepath.Ext(input), ".zip") {
		return nil
	}
	archive, err := zip.OpenReader(input)
	if err != nil {
		return nil // the input stage says what is wrong with it
	}
	defer func() { _ = archive.Close() }()
	name := ""
	for _, file := range archive.File {
		if (file.Name == authordir.Config || strings.HasSuffix(file.Name, "/"+authordir.Config)) && (name == "" || len(file.Name) < len(name)) {
			name = file.Name
		}
	}
	if name == "" {
		return nil
	}
	file, err := archive.Open(name)
	if err != nil {
		return nil
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, mostConfigBytes))
	if err != nil {
		return nil
	}
	place := input + ": " + name
	value, err := ojson.Decode(strings.NewReader(stripComments(string(data))))
	if err != nil {
		failRuntime("%s: not valid JSONC (%s)", place, jsonMessage(err))
	}
	settings, _ := value.(ojson.Object)
	if !settings.Has(describerSetting) {
		return nil
	}
	if !validDescriptionMacros(settings.Get(describerSetting)) {
		failRuntime("%s: \"%s\" must be %s", place, describerSetting, describerExpected)
	}
	macros, _ := settings.Get(describerSetting).(ojson.Object)
	return macros
}

// descriptionMacros are the entries of the setting, and of the archive's own, as NAME=ARGUMENT, sorted.
func descriptionMacros(settings ojson.Object, input string) []string {
	macros, _ := settings.Get(describerSetting).(ojson.Object)
	macros = mergeSettings(bareNames(macros), bareNames(archivedMacros(input)))
	entries := make([]string, 0, len(macros))
	for _, pair := range macros {
		entries = append(entries, fmt.Sprintf("%s=%v", pair.Key(), pair.Value()))
	}
	slices.Sort(entries)
	return entries
}

// bareNames are the macros without the backslash a name may be written with; the last entry of a name counts.
func bareNames(macros ojson.Object) ojson.Object {
	bare := ojson.Object{}
	for _, pair := range macros {
		bare = bare.Set(strings.TrimPrefix(pair.Key(), `\`), pair.Value())
	}
	return bare
}
