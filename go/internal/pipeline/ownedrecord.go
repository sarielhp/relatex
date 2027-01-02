package pipeline

import (
	"cmp"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/engine"
	"github.com/sarielhp/relatex/internal/fspath"
	"github.com/sarielhp/relatex/internal/input"
	"github.com/sarielhp/relatex/internal/lockfile"
	"github.com/sarielhp/relatex/internal/ojson"
)

// ownedState is the content of owned.json. Entries are the names alone, all that the records before 0.3.115 had.
type ownedState struct {
	Root    string    `json:"root"`
	Entries []string  `json:"entries"`
	Files   ownership `json:"files"`
	Stale   ownership `json:"stale"` // what a failed run moved to _stale
	// Older says that the digests were found afterwards, for a record that had names alone.
	Older bool `json:"older"`
}

// OutputCheck says what CheckOutput found it could check before the conversion.
type OutputCheck int

const (
	// Unchecked is an output directory nobody looked at.
	Unchecked OutputCheck = iota
	// DirectoriesChecked leaves the EPUB and the tagged PDF, whose names need the paper's main file.
	DirectoriesChecked
	// AllChecked leaves nothing.
	AllChecked
)

// ownedState reads the record of the output root; nothing for a root without one.
func (c *conversion) ownedState() ownedState {
	state, _ := readOwnedState(c.outputRecords())
	return state
}

// readOwnedState reads the record in a directory and says whether there is one. Only plain names count as entries.
func readOwnedState(records string) (state ownedState, found bool) {
	data, err := os.ReadFile(filepath.Join(records, ownedRecord))
	if err != nil || json.Unmarshal(data, &state) != nil {
		return ownedState{}, false
	}
	state.Entries = decodeEntries(data)
	for _, record := range []ownership{state.Files, state.Stale} {
		maps.DeleteFunc(record, func(name string, _ map[string][]string) bool { return !plainName(name) })
	}
	return state, true
}

// write writes the record. The names are written too: a relatex before 0.3.115 reads only them.
func (state ownedState) write(records string) {
	mkdirAll(records)
	writeOrdered(filepath.Join(records, ownedRecord), ojson.Object{{"root", state.Root}, {"entries", stringList(slices.Sorted(maps.Keys(state.Files)))},
		{"files", state.Files.object()}, {"stale", state.Stale.object()}, {"older", state.Older}})
}

// writeOwnedState records what relatex has in the output root and in _stale.
func (c *conversion) writeOwnedState(files, stale ownership) {
	ownedState{Root: c.output, Files: files, Stale: stale}.write(c.outputRecords())
	removeFile(filepath.Join(c.output, deliveredMarker)) // of an earlier layout
}

// lockRecords keeps other conversions from the record and from the entries it names until release. On a file system
// without locks the conversion goes on as it did before there was one.
func lockRecords(records string) (release func()) {
	mkdirAll(records)
	file, err := os.OpenFile(filepath.Join(records, "owned.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return func() {}
	}
	_ = lockfile.Lock(file)
	return func() {
		_ = lockfile.Unlock(file)
		_ = file.Close()
	}
}

// lockProduct keeps the other papers of the directory from the product they share until release.
func (c *conversion) lockProduct() (release func()) {
	return lockRecords(filepath.Join(cmp.Or(c.options.Records, filepath.Join(absolutePath(c.options.Work), "_records")), "_product"))
}

// withdrawProduct sets the product aside after a failure, but not while another paper's is delivered from it. What goes wrong here
// must not hide the failure itself.
func (c *conversion) withdrawProduct(message string) {
	defer func() { _ = recover() }()
	defer c.lockProduct()()
	setAsideProducts(c.product, message)
}

// adoptOlderRecords gives the records of the paper that have names alone (before 0.3.115) the digests of the files,
// from the last product. It does so for every output directory of the paper, before anything replaces that product: a
// file whose digest is not found is not known to be relatex's.
func (c *conversion) adoptOlderRecords() {
	written := productListing([]string{c.product, filepath.Join(filepath.Dir(c.options.Records), "product")})
	records, _ := filepath.Glob(filepath.Join(c.options.Records, "*", ownedRecord))
	for _, record := range records {
		if state, _ := readOwnedState(filepath.Dir(record)); state.Files == nil && filepath.IsAbs(state.Root) {
			adopt(filepath.Dir(record), state.Root, state.Entries, written)
		}
	}
	if c.output == "" {
		return
	}
	if _, found := readOwnedState(c.outputRecords()); found || c.holdsInput() {
		return
	}
	// An output root of the layouts before there was a record: its own hidden marker, else its own manifest.
	if data, err := os.ReadFile(filepath.Join(c.output, deliveredMarker)); err == nil {
		adopt(c.outputRecords(), c.output, decodeEntries(data), written)
		return
	}
	own := manifestFiles(c.output)
	adopt(c.outputRecords(), c.output, productEntries(c.output), func(name, relative, file string) []string {
		if name == productManifest {
			return []string{digestOf(file)}
		}
		return confirmed(file, []string{own[strings.TrimSuffix(name+"/"+relative, "/")]})
	})
}

// adopt writes the record of an output directory whose earlier one had the names alone, or was none.
func adopt(records, root string, names []string, digests func(name, relative, file string) []string) {
	stale := filepath.Join(records, staleDirectory)
	set, _ := os.ReadDir(stale)
	aside := make([]string, 0, len(set))
	for _, entry := range set {
		aside = append(aside, entry.Name())
	}
	if len(names)+len(aside) == 0 {
		return
	}
	defer lockRecords(records)()
	if state, _ := readOwnedState(records); state.Files == nil { // another conversion may have done it meanwhile
		ownedState{Root: root, Files: inventory(root, names, digests), Stale: inventory(stale, aside, digests), Older: true}.write(records)
	}
}

// productListing gives the digests of the files that are, by the manifest of one of the products or of what a failed
// run set aside of one, copies of its files.
func productListing(products []string) func(name, relative, file string) []string {
	var listings []map[string]string
	for _, product := range products {
		for _, directory := range []string{product, filepath.Join(product, staleDirectory)} {
			if files := manifestFiles(directory); files != nil {
				listings = append(listings, files)
			}
		}
	}
	return func(name, relative, file string) []string {
		var digests []string
		for _, files := range listings {
			digests = append(digests, productDigests(files, name, relative)...)
		}
		return confirmed(file, digests)
	}
}

// confirmed is the digest of a file when it is one of those listed. An empty file proves nothing.
func confirmed(file string, digests []string) []string {
	info, err := os.Lstat(file)
	if err != nil || info.Size() == 0 || len(digests) == 0 {
		return nil
	}
	digest := digestOf(file)
	if digest == "" || !slices.Contains(digests, digest) {
		return nil
	}
	return []string{digest}
}

// deliveredInventory is the ownership of the staged entries. The publication has just listed the digests of the
// product they were copied from; a file it does not list is read, and so is a page that may have been changed on the way.
func (c *conversion) deliveredInventory(staged string, names []string) ownership {
	files := manifestFiles(c.product)
	return inventory(staged, names, func(name, relative, file string) []string {
		changed := (c.options.FoldSteps || c.options.OpenFormulas) && strings.HasSuffix(file, ".html")
		if digests := productDigests(files, name, relative); len(digests) > 0 && !changed {
			return digests
		}
		return []string{digestOf(file)}
	})
}

// checkDeliveries refuses to replace what relatex did not write, or what changed since, and says what to move. found
// is what stands in the output root by the names of the record.
func (c *conversion) checkDeliveries(state ownedState, names []string, found func(recorded string) standing) {
	for _, name := range names {
		if _, err := os.Lstat(filepath.Join(c.output, name)); os.IsNotExist(err) {
			continue
		}
		const advice = "move it away or choose another output directory with -o DIR"
		recorded := state.Files.recordedName(c.output, name)
		if state.Files[recorded] == nil {
			fail("%s exists in %s and relatex did not write it; %s", name, c.output, advice)
		}
		stands := found(recorded)
		if stands.whole() {
			continue
		}
		first, more, once := name, "", "" // the entry itself when it holds no file at all
		if others := stands.strangers; len(others) > 0 {
			first = others[0]
			if len(others) > 1 {
				more = " (and " + strings.Join(others[1:min(len(others), 4)], ", ") + ")"
			}
		}
		if state.Older {
			once = ". This is asked once after an update from relatex 0.3.114 or older, which did not record its files: " +
				"if nothing in " + name + " is yours, removing it is enough"
		}
		fail("%s%s in %s is not as relatex wrote it (yours, or changed since), and this conversion would replace %s; %s%s",
			first, more, c.output, name, advice, once)
	}
}

// replaceDelivered puts the staged entries in the place of relatex's own, which it checks and moves out of the way
// immediately before. Entries that are not requested and not all relatex's stay. Both versions are on the record while
// one replaces the other, so that a run cut off here knows either as its own.
func (c *conversion) replaceDelivered(staged string, names []string) {
	fresh := c.deliveredInventory(staged, names)
	earlier := command.MakeTemp(staged, ".earlier-")
	records := c.outputRecords()
	defer lockRecords(records)()
	state := c.ownedState()
	found := state.Files.lookAll(c.output)
	c.checkDeliveries(state, names, func(recorded string) standing { return found[recorded] })
	c.writeOwnedState(state.Files.with(fresh), state.Stale)
	for name, stands := range found {
		if stands.whole() {
			rename(filepath.Join(c.output, name), filepath.Join(earlier, name))
		}
		if stands.whole() || !stands.known {
			delete(state.Files, name)
		}
	}
	for _, name := range names {
		rename(filepath.Join(staged, name), filepath.Join(c.output, name))
	}
	if c.clearStale(state.Stale) {
		state.Stale = nil
	}
	c.writeOwnedState(state.Files.with(fresh), state.Stale)
	clearNote(records)
}

// clearStale is clearAside for the _stale of the output root's records.
func (c *conversion) clearStale(stale ownership) bool {
	directory := filepath.Join(c.outputRecords(), staleDirectory)
	return clearAside(directory, func(name string) bool { return stale.look(directory, name).whole() })
}

// setAsideOwned moves relatex's own entries of the output root to its records after a failure, takes them off the
// record, and says whether the note was written. The failure being reported matters more: it never fails.
func (c *conversion) setAsideOwned(message string) (noted bool) {
	defer func() { _ = recover() }()
	defer lockRecords(c.outputRecords())()
	state, owned := c.ownedState(), c.owned()
	if len(owned) == 0 || !c.clearStale(state.Stale) {
		return false
	}
	stale := ownership{}
	for _, name := range owned {
		stale[name] = state.Files[name]
	}
	// Both places are on the record while the entries move: a run cut off here knows them in either.
	c.writeOwnedState(state.Files, stale)
	noted = setAsideNames(c.output, c.outputRecords(), owned, message)
	maps.DeleteFunc(state.Files, func(name string, _ map[string][]string) bool {
		_, err := os.Lstat(filepath.Join(c.output, name))
		return os.IsNotExist(err)
	})
	c.writeOwnedState(state.Files, stale)
	return noted
}

// CheckOutput refuses, before LaTeX runs, an output or product directory that holds something relatex did not
// write where this conversion would write. It says what it could check.
func CheckOutput(options Options) (checked OutputCheck, err error) {
	defer recovered(&err)
	c := &conversion{options: options, input: realPath(options.Input)}
	if options.Main == "" {
		c.options.Main = onlyMain(c.input, options.MainIgnore)
	}
	c.placeOutput()
	if c.jobName() == "" {
		return DirectoriesChecked, nil
	}
	return AllChecked, nil
}

// onlyMain is the only .tex file at the top of a directory besides the ignored ones, which the conversion takes for
// the main file; "" when there is none or a choice.
func onlyMain(directory string, ignore []string) string {
	if ignore == nil {
		ignore = input.Companions
	}
	entries, _ := os.ReadDir(directory)
	var found []string
	for _, entry := range entries {
		name := entry.Name()
		if strings.EqualFold(filepath.Ext(name), ".tex") && !entry.IsDir() &&
			!slices.ContainsFunc(ignore, func(ignored string) bool { return strings.EqualFold(ignored, name) }) {
			found = append(found, name)
		}
	}
	if len(found) != 1 {
		return ""
	}
	return found[0]
}

// jobName is the paper's name, which the EPUB and the tagged PDF have: that of its PDF, else of its main file, ""
// while neither is known.
func (c *conversion) jobName() string {
	for _, file := range []string{c.pdf, c.options.Job, c.options.Main} {
		if file != "" {
			return engine.JobName(file)
		}
	}
	return ""
}

// placeOutput settles the output and product directories and checks them.
func (c *conversion) placeOutput() {
	if c.options.Output != "" {
		if c.options.Records == "" {
			// A caller without a project cache keeps the records in the run's own work directory.
			c.options.Records = filepath.Join(absolutePath(c.options.Work), "_records")
		}
		c.output = absolutePath(c.options.Output)
	}
	if c.options.Product != "" {
		c.product = absolutePath(c.options.Product)
	}
	c.checkOutputEarly()
	if c.product != "" {
		checkOutput(c.product)
		refuseAddedFiles(c.product)
	}
}

// checkOutputEarly refuses an entry of the requested formats that is not relatex's before the work starts. While the
// paper's name is not known, the EPUB and the tagged PDF are left to the check that knows it.
func (c *conversion) checkOutputEarly() {
	if c.output == "" || c.options.ProductsOnly || c.options.OutputChecked == AllChecked {
		return
	}
	c.adoptOlderRecords()
	job := c.jobName()
	var names []string
	for _, item := range (&conversion{options: c.options, pdf: job + ".pdf"}).deliveries("") {
		if named := item.name == job+".epub" || item.name == job+"-tagged.pdf"; named && job == "" || !named && c.options.OutputChecked != Unchecked {
			continue
		}
		names = append(names, item.name)
	}
	state := c.ownedState()
	c.checkDeliveries(state, names, func(recorded string) standing { return state.Files.look(c.output, recorded) })
}

// realOr is a path with every link resolved, or as it is when it cannot be.
func realOr(name string) string {
	if resolved, err := fspath.Real(name); err == nil {
		return resolved
	}
	return name
}
