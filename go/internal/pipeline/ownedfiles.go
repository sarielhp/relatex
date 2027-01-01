package pipeline

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/fspath"
	"github.com/sarielhp/relatex/internal/ojson"
)

// ownership is what a record says relatex put into a directory: for each entry its files, by their path in the
// entry ("" for an entry that is a file itself), with the digests they may have (two while a delivery replaces
// one version by the next). A name alone says nothing: the author may have put something else in its place.
type ownership map[string]map[string][]string

// standing is what is found where an entry was put: the files relatex did not write or that changed since (their
// paths from the directory), and whether any file of relatex's is there.
type standing struct {
	strangers []string
	known     bool
}

// whole is whether relatex's files are there and nothing else.
func (s standing) whole() bool { return s.known && len(s.strangers) == 0 }

// fileKnown is whether a file has one of the digests.
func fileKnown(file string, digests []string) bool {
	return len(digests) > 0 && regular(file) && slices.Contains(digests, digestOf(file))
}

// regular is whether a path names a regular file itself, not by a link.
func regular(file string) bool {
	info, err := os.Lstat(file)
	return err == nil && info.Mode().IsRegular()
}

// digestOf is a file's digest, "" for one that cannot be read.
func digestOf(file string) (digest string) {
	defer func() {
		if recover() != nil {
			digest = ""
		}
	}()
	return command.FileDigest(file)
}

// look is what stands in directory where the entry was put. An empty directory among relatex's files is nothing.
func (o ownership) look(directory, name string) standing {
	var found standing
	root := filepath.Join(directory, name)
	files := o[name]
	_ = filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		relative := entryPath(root, file)
		switch {
		case err != nil:
			if !os.IsNotExist(err) {
				found.strangers = append(found.strangers, path.Join(name, relative))
			}
		case entry.IsDir():
		case fileKnown(file, files[relative]):
			found.known = true
		case !madeBeside(root, relative, files):
			found.strangers = append(found.strangers, path.Join(name, relative))
		}
		return nil
	})
	return found
}

// lookAll is look for every entry.
func (o ownership) lookAll(directory string) map[string]standing {
	found := map[string]standing{}
	for name := range o {
		found[name] = o.look(directory, name)
	}
	return found
}

// whole are the entries that are in directory and hold nothing but what relatex wrote there.
func (o ownership) whole(directory string) []string {
	return slices.DeleteFunc(slices.Sorted(maps.Keys(o)), func(name string) bool { return !o.look(directory, name).whole() })
}

// entryPath is a file's path in its entry, "" for the entry itself.
func entryPath(root, file string) string {
	relative, _ := filepath.Rel(root, file)
	if relative == "." {
		return ""
	}
	return filepath.ToSlash(relative)
}

// fileManagerFile is whether a file is one that Finder or Explorer leaves in the directories it shows.
func fileManagerFile(name string) bool {
	return slices.ContainsFunc([]string{".DS_Store", "Thumbs.db", "desktop.ini"}, func(known string) bool { return strings.EqualFold(name, known) })
}

// madeBeside is whether a program made the file from relatex's own by itself, so that nothing of the author's is
// in it: the PDF Typst writes beside an unchanged main.typ (typst compile, or an editor's preview), the swap file
// vim keeps while an unchanged file is open and nothing was typed in it, and the records of the file managers.
func madeBeside(root, relative string, known map[string][]string) bool {
	file := filepath.Join(root, filepath.FromSlash(relative))
	if !regular(file) {
		return false
	}
	folder, name := path.Split(relative)
	if fileManagerFile(name) {
		return true
	}
	unchanged := func(name string) bool {
		return fileKnown(filepath.Join(root, filepath.FromSlash(folder+name)), known[folder+name])
	}
	if stem, isPDF := strings.CutSuffix(name, ".pdf"); isPDF && unchanged(stem+".typ") {
		return typstMade(file)
	}
	opened, isSwap := strings.CutSuffix(name, ".swp")
	return isSwap && strings.HasPrefix(opened, ".") && unchanged(opened[1:]) && nothingUnsaved(file)
}

// nothingUnsaved is whether a vim swap file says that its text is the one of the file on disk. The last byte of the name in its first
// block (vim's b0_dirty) is not zero while words typed are in the swap file alone.
func nothingUnsaved(file string) bool {
	source, err := os.Open(file)
	if err != nil {
		return false
	}
	defer func() { _ = source.Close() }()
	const opening, dirty = "b0VIM ", 1007
	head := make([]byte, dirty+1)
	if _, err := io.ReadFull(source, head); err != nil {
		return false
	}
	return bytes.HasPrefix(head, []byte(opening)) && head[dirty] == 0
}

// typstMade is whether a file is a PDF that names Typst as the program that made it. It is read in pieces.
func typstMade(file string) bool {
	source, err := os.Open(file)
	if err != nil {
		return false
	}
	defer func() { _ = source.Close() }()
	const opening, creator, piece = "%PDF-", "Typst ", 64 << 10
	buffer, kept := make([]byte, len(creator)+piece), 0
	for first := true; ; first = false {
		count, err := io.ReadFull(source, buffer[kept:])
		data := buffer[:kept+count]
		if first && !bytes.HasPrefix(data, []byte(opening)) {
			return false
		}
		if bytes.Contains(data, []byte(creator)) {
			return true
		}
		if err != nil {
			return false
		}
		kept = copy(buffer, data[len(data)-len(creator):]) // the name may lie across two pieces
	}
}

// present are the paths in directory of relatex's own files in one entry.
func (o ownership) present(directory, name string) []string {
	var files []string
	for _, relative := range slices.Sorted(maps.Keys(o[name])) {
		if file := filepath.Join(directory, name, filepath.FromSlash(relative)); fileKnown(file, o[name][relative]) {
			files = append(files, file)
		}
	}
	return files
}

// paths are what a snapshot of the paper leaves out of directory: the entries that are all relatex's, and of the
// others only relatex's own files.
func (o ownership) paths(directory string) []string {
	paths := []string{}
	for name, stands := range o.lookAll(directory) {
		if stands.whole() {
			paths = append(paths, filepath.Join(directory, name))
		} else {
			paths = append(paths, o.present(directory, name)...)
		}
	}
	return paths
}

// recordedName is the name the record has for what stands at name in directory: on a file system that takes
// paper.epub and Paper.epub for one file, the record may have the other spelling.
func (o ownership) recordedName(directory, name string) string {
	info, err := os.Lstat(filepath.Join(directory, name))
	if o[name] != nil || err != nil {
		return name
	}
	for _, other := range slices.Sorted(maps.Keys(o)) {
		if strings.EqualFold(other, name) {
			if spelled, err := os.Lstat(filepath.Join(directory, other)); err == nil && os.SameFile(info, spelled) {
				return other
			}
		}
	}
	return name
}

// with is both ownerships together.
func (o ownership) with(other ownership) ownership {
	both := ownership{}
	for _, one := range []ownership{o, other} {
		for name, files := range one {
			if both[name] == nil {
				both[name] = map[string][]string{}
			}
			for relative, digests := range files {
				both[name][relative] = append(slices.Clone(both[name][relative]), digests...)
			}
		}
	}
	return both
}

// object is the ownership as it is written, in a fixed order.
func (o ownership) object() ojson.Object {
	entries := ojson.Object{}
	for _, name := range slices.Sorted(maps.Keys(o)) {
		files := ojson.Object{}
		for _, relative := range slices.Sorted(maps.Keys(o[name])) {
			files = append(files, ojson.Pair{relative, stringList(slices.Compact(slices.Sorted(slices.Values(o[name][relative]))))})
		}
		entries = append(entries, ojson.Pair{name, files})
	}
	return entries
}

// inventory is the ownership of the named entries of a directory, with the digests that digests gives for a file.
func inventory(directory string, names []string, digests func(name, relative, file string) []string) ownership {
	found := ownership{}
	for _, name := range names {
		root := filepath.Join(directory, name)
		if _, err := os.Lstat(root); err != nil {
			continue
		}
		files := map[string][]string{}
		_ = filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
			if err != nil || !entry.Type().IsRegular() {
				return nil
			}
			relative := entryPath(root, file)
			if listed := digests(name, relative, file); len(listed) > 0 {
				files[relative] = listed
			}
			return nil
		})
		found[name] = files
	}
	return found
}

// deliveredFrom are the paths in a full product that a file of the output root is copied from: the file at the path
// relative ("" for an entry that is a file) in the entry name. A page of a split book replaces the whole page.
func deliveredFrom(name, relative string) []string {
	if relative == "" {
		if job, tagged := strings.CutSuffix(name, "-tagged.pdf"); tagged {
			return []string{"pdf-ua/" + job + ".pdf"}
		}
		if strings.HasSuffix(name, "-accessibility.html") {
			return []string{"accessibility.html"}
		}
		return []string{name}
	}
	if name == "html" {
		sources := []string{SplitDirectory + "/" + relative, "html/" + relative}
		if relative == "accessibility.html" {
			sources = append(sources, relative)
		}
		return sources
	}
	for format, renamed := range formatDirectories {
		if renamed == name {
			return []string{strings.ReplaceAll(format, ".", "-") + "/" + relative}
		}
	}
	return []string{name + "/" + relative}
}

// productDigests are the digests a product's manifest lists for a delivered file.
func productDigests(files map[string]string, name, relative string) []string {
	var digests []string
	for _, source := range deliveredFrom(name, relative) {
		if digest := files[source]; digest != "" {
			digests = append(digests, digest)
		}
	}
	return digests
}

// clearAside makes room for the next _stale: it deletes the one there when every entry of it is relatex's, and else
// renames it kept-TIME, for its files may be the author's. It is false when neither can be done; then all is as it was.
func clearAside(directory string, whole func(name string) bool) bool {
	entries, err := os.ReadDir(directory)
	if os.IsNotExist(err) {
		return true
	}
	if err == nil && !slices.ContainsFunc(entries, func(entry os.DirEntry) bool { return !whole(entry.Name()) }) {
		return os.RemoveAll(directory) == nil
	}
	// Beside it: a directory that cannot be read cannot move into another one either.
	kept := filepath.Join(filepath.Dir(directory), "kept-"+time.Now().Format("20060102-150405.000000"))
	if _, err := os.Lstat(kept); err == nil {
		return false
	}
	if err := fspath.Replace(directory, kept); err != nil {
		fmt.Fprintf(os.Stderr, "%s holds files that relatex did not write and stays as it is: %v\n", directory, err)
		return false
	}
	fmt.Fprintf(os.Stderr, "Files that relatex did not write were in %s; they are now in %s\n", directory, kept)
	return true
}
