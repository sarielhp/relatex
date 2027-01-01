package pipeline

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/ojson"
)

// productManifest is the list a publication keeps of its own files, with their digests.
const productManifest = "manifest.json"

// taggedPDF is what `relatex tag-pdf` adds to a product after its manifest is written.
const taggedPDF = "pdf-ua2"

var fileDigest = regexp.MustCompile(`\A[0-9a-f]{64}\z`)

// workspaceDirectories are the service directories command.Workspace gives the tools a stage runs, and where command.Scratch puts the
// passing directories of a stage, the browser's profile among them.
var workspaceDirectories = []string{"_tmp", "_cache", "_config", "_scratch"}

// publishable is whether an entry of the export stage is a product: not the layer receipt (stage.json) or a service directory.
// A published _scratch stopped the next conversion, which did not know it as relatex's own.
func publishable(name string) bool {
	return name != "stage.json" && !strings.HasPrefix(name, ".") && !slices.Contains(workspaceDirectories, name)
}

// manifestFiles are the files the manifest.json of an earlier publication in the directory lists, with their
// digests. Many programs write a manifest.json, so only one that has the form of relatex's says anything: every
// value a digest, and relatex's own provenance.json among the files; nil for any other.
func manifestFiles(directory string) map[string]string {
	manifest := filepath.Join(directory, productManifest)
	if !isFile(manifest) {
		return nil
	}
	value, err := ojson.ReadFile(manifest)
	if err != nil {
		return nil
	}
	listed, ok := ojson.Plain(value).(map[string]any)
	if !ok || listed["provenance.json"] == nil {
		return nil
	}
	files := map[string]string{}
	for name, digest := range listed {
		text, isText := digest.(string)
		if !isText || !fileDigest.MatchString(text) {
			return nil
		}
		files[name] = text
	}
	return files
}

// productEntries are the entries of a directory that an earlier publication wrote there: the ones its manifest
// lists, and the manifest. Anything else in the directory is not relatex's, whatever its name, nor is a listed
// directory with a file the manifest does not list in it; nothing may delete, move or replace those.
func productEntries(directory string) []string {
	files := manifestFiles(directory)
	if files == nil {
		return nil
	}
	added := addedFiles(directory, files)
	listed := map[string]bool{productManifest: true, taggedPDF: ownTaggedPDF(filepath.Join(directory, taggedPDF))}
	for name := range files {
		first, _, _ := strings.Cut(name, "/")
		listed[first] = !slices.ContainsFunc(added, func(file string) bool { return file == first || strings.HasPrefix(file, first+"/") })
	}
	entries, _ := os.ReadDir(directory)
	var names []string
	for _, entry := range entries {
		// Listed names count as they are: a paper may be called run-1.tex or _main.tex.
		if listed[entry.Name()] {
			names = append(names, entry.Name())
		}
	}
	return names
}

// addedFiles are the files in the directories the manifest lists that it does not list itself, a file or a link in the
// place of such a directory, the files of a directory in the place of a listed file, and what cannot be read there.
func addedFiles(directory string, files map[string]string) []string {
	folders := map[string]bool{}
	for name := range files {
		first, _, _ := strings.Cut(name, "/")
		folders[first] = true
	}
	var added []string
	for _, folder := range slices.Sorted(maps.Keys(folders)) {
		_ = filepath.WalkDir(filepath.Join(directory, folder), func(file string, entry fs.DirEntry, err error) error {
			if err != nil {
				if !os.IsNotExist(err) {
					added = append(added, entryPath(directory, file))
				}
				return nil
			}
			if entry.IsDir() || fileManagerFile(entry.Name()) {
				return nil
			}
			if name := entryPath(directory, file); files[name] == "" {
				added = append(added, name)
			}
			return nil
		})
	}
	return added
}

// ownTaggedPDF is whether a directory is what `relatex tag-pdf` writes and no more: its receipt, and the PDF that names.
func ownTaggedPDF(directory string) bool {
	value, err := ojson.ReadFile(filepath.Join(directory, "export.json"))
	if err != nil {
		return false
	}
	receipt, _ := ojson.Plain(value).(map[string]any)
	tagging, _ := receipt["tagging"].(map[string]any)
	written, _ := tagging["pdf"].(string)
	entries, err := os.ReadDir(directory)
	return err == nil && written != "" && !slices.ContainsFunc(entries, func(entry os.DirEntry) bool {
		return !entry.Type().IsRegular() || entry.Name() != "export.json" && entry.Name() != filepath.Base(written) && !fileManagerFile(entry.Name())
	})
}

// refuseAddedFiles stops, before the work starts, a publication into a directory whose earlier publication has
// files of someone else in its directories.
func refuseAddedFiles(directory string) {
	if added := addedFiles(directory, manifestFiles(directory)); len(added) > 0 {
		fail("%s in %s is not on the list of what relatex wrote there (%s); move it away or choose another directory",
			added[0], directory, productManifest)
	}
}

// holdsPublication is whether relatex published into a directory before: its products are there, or a failed run
// set them aside.
func holdsPublication(directory string) bool {
	return len(productEntries(directory)) > 0 || len(productEntries(filepath.Join(directory, staleDirectory))) > 0
}

// refuseForeignEntries stops a publication that would replace an entry relatex did not write.
func refuseForeignEntries(staged, output string, owned []string) {
	fresh, err := os.ReadDir(staged)
	if err != nil {
		fail("%v", err)
	}
	for _, entry := range fresh {
		if _, err := os.Lstat(filepath.Join(output, entry.Name())); err == nil && !slices.Contains(owned, entry.Name()) {
			fail("%s exists in %s and relatex did not write it; move it away or choose another directory", entry.Name(), output)
		}
	}
}

// clearSetAside removes what a failed run left in a directory the user named: its note, and _stale/ when it
// holds a publication. Another _stale/ or note is the author's.
func clearSetAside(directory string) {
	clearProductAside(directory)
	clearNote(directory)
}

// clearProductAside is clearAside for the _stale/ of a directory the user named: false for one of the author's, which
// holds no publication, and true when there is none.
func clearProductAside(directory string) bool {
	stale := filepath.Join(directory, staleDirectory)
	if _, err := os.Lstat(stale); os.IsNotExist(err) {
		return true
	}
	owned := productEntries(stale)
	return len(owned) > 0 && clearAside(stale, func(name string) bool { return slices.Contains(owned, name) })
}

// clearNote removes the note of a failed run.
func clearNote(directory string) {
	if note := filepath.Join(directory, failureNote); !foreignNote(note) {
		_ = os.Remove(note)
	}
}

// foreignNote is whether something that is not a failed run's note stands in its place.
func foreignNote(note string) bool {
	if _, err := os.Lstat(note); err != nil {
		return false
	}
	data, err := os.ReadFile(note)
	return err != nil || !regular(note) || !strings.HasPrefix(string(data), failureOpening)
}
