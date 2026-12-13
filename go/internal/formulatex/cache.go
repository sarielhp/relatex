package formulatex

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/sarielhp/relatex/internal/authormath"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/lockfile"
	"github.com/sarielhp/relatex/internal/texsandbox"
)

// Version names the serializer's output: a change to what Write writes for some MathML changes it,
// so cached outcomes of the old serializer are not used.
const Version = "4"

func digest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// cacheEpoch separates the outcomes kept since the retypesetting run is sandboxed (decision 129,
// amendment 7) from older ones, which may record a run luaotfload stopped under the caller's
// openout_any=p as "not typeset" for every formula. It is the outcome cache's alone: the stage keys
// keep Version.
const cacheEpoch = "sandboxed"

// keyPrefix is what every outcome depends on besides the MathML: the serializer, the preamble,
// the collector and the TeX installation.
func keyPrefix(doctor *texsandbox.Doctor, root string) string {
	return digest(strings.Join([]string{Version, cacheEpoch, Preamble, authormath.CollectorDigest(root), doctor.Fingerprint()}, "\x00"))
}

// prefixDigest is the "p" of a cache line: the first 16 digits of the prefix digest.
func prefixDigest(prefix string) string {
	if len(prefix) >= 16 {
		return prefix[:16]
	}
	return digest(prefix)[:16]
}

// mathmlDigest is the "k" of a cache line and the in-memory key of a formula: the digest of its
// MathML, with nothing else in it.
func mathmlDigest(mathml string) string {
	return digest(mathml)
}

// cacheFile is the one file a paper's verdicts live in: <project>/_cache/formula-tex.jsonl, in the
// persistent project directory that also holds the stage cache. It is deleted with that directory,
// so no separate pruning keeps it in bounds.
func cacheFile(project string) string {
	return filepath.Join(project, "_cache", "formula-tex.jsonl")
}

// cacheLine is one line of formula-tex.jsonl: the prefix the verdict belongs to, the formula's
// MathML digest, and the outcome.
type cacheLine struct {
	P string `json:"p"`
	K string `json:"k"`
	O result `json:"o"`
}

func validStatus(status string) bool {
	return status == "verified" || status == "failed"
}

// outcomeCache is one paper's loaded cache: the verdicts of the current prefix, read once when the
// check starts and appended to as outcomes are known. The cache is best-effort throughout: a cache
// that cannot be read, rewritten or appended to costs a later run its reuse, never the verdicts of
// this one (loadOutcomeCache reports the failure, CheckFormulas warns once and goes on with an
// empty-path cache). A nil path (an empty project directory) keeps nothing.
type outcomeCache struct {
	path   string
	prefix string // prefixDigest form, as written in the lines
	order  []string
	lines  map[string]cacheLine
}

func newOutcomeCache(path, prefix string) *outcomeCache {
	return &outcomeCache{path: path, prefix: prefix, lines: map[string]cacheLine{}}
}

// loadOutcomeCache loads the paper's file once for this check. The file is taken under its
// flock before it is read, and the lock is held through any compaction below, so no append
// lands between the snapshot and a rewrite. Only lines of the current prefix are kept; when
// the file also holds other-prefix lines, duplicates or malformed lines it is rewritten
// compacted (see rewriteLocked). A torn last line (no trailing newline) alone does not
// rewrite: it is skipped here, and the next append starts with a newline (see appendLine).
// An empty project directory caches nothing: no file is read or written. Any other failure
// is returned for the caller to degrade best-effort (CheckFormulas warns once and continues
// with an empty in-memory cache). The old global cache directory is removed in the
// background on first use in the process (see removeGlobalCache).
func loadOutcomeCache(project, prefix string) (*outcomeCache, error) {
	removeGlobalCache()
	cache := newOutcomeCache("", prefixDigest(prefix))
	if project == "" {
		return cache, nil
	}
	cache.path = cacheFile(project)
	file, err := os.OpenFile(cache.path, os.O_RDWR, 0o644)
	if err != nil {
		if os.IsNotExist(err) {
			return cache, nil
		}
		return nil, err
	}
	defer func() { _ = file.Close() }()
	if lockErr := lockfile.Lock(file); lockErr != nil {
		return nil, lockErr
	}
	defer func() { _ = lockfile.Unlock(file) }()
	content, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}
	order, lines, dirty, parseErr := parseCacheLines(content, cache.prefix)
	if parseErr != nil {
		return nil, parseErr
	}
	cache.order, cache.lines = order, lines
	if dirty {
		if rewriteErr := cache.rewriteLocked(file); rewriteErr != nil {
			return nil, rewriteErr
		}
	}
	return cache, nil
}

// parseCacheLines reads one cache file's content: the lines of this prefix, the first line
// of each formula, in file order. dirty reports that the file holds lines a compaction
// would drop (malformed lines, another prefix's verdicts, duplicates). A torn last line is
// skipped without dirtying the file on its own: the next append starts a fresh line after
// it, and the load after that drops the fragment as malformed.
func parseCacheLines(content []byte, prefix string) (order []string, lines map[string]cacheLine, dirty bool, err error) {
	lines = map[string]cacheLine{}
	if len(content) > 0 && content[len(content)-1] != '\n' {
		if last := bytes.LastIndexByte(content, '\n'); last >= 0 {
			content = content[:last+1]
		} else {
			content = nil
		}
	}
	scanner := bufio.NewScanner(bytes.NewReader(content))
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		var line cacheLine
		if err := json.Unmarshal(scanner.Bytes(), &line); err != nil || line.K == "" || !validStatus(line.O.Status) {
			dirty = true // malformed lines are dropped by the compaction
			continue
		}
		if line.P != prefix {
			dirty = true // a verdict of another prefix: a tex/ change or TeX update orphaned it
			continue
		}
		if _, seen := lines[line.K]; seen {
			dirty = true // the first line of a formula stands; later duplicates go
			continue
		}
		lines[line.K] = line
		order = append(order, line.K)
	}
	if scanErr := scanner.Err(); scanErr != nil {
		return nil, nil, false, scanErr
	}
	return order, lines, dirty, nil
}

// lookup answers a formula's verdict from the loaded lines, when it has one.
func (cache *outcomeCache) lookup(key string) (result, bool) {
	line, found := cache.lines[key]
	if !found || !validStatus(line.O.Status) {
		return result{}, false
	}
	return line.O, true
}

// store appends one new outcome to the paper's file: one write under the file's flock, so other
// processes never read a half line from this one. A cache that cannot be written only costs a
// later run its reuse.
func (cache *outcomeCache) store(key string, outcome result) {
	if cache.path == "" || !validStatus(outcome.Status) {
		return
	}
	line := cacheLine{P: cache.prefix, K: key, O: outcome}
	data, err := json.Marshal(line)
	if err != nil {
		return
	}
	if err := cache.appendLine(append(data, '\n')); err != nil {
		return
	}
	if _, seen := cache.lines[key]; !seen {
		cache.order = append(cache.order, key)
	}
	cache.lines[key] = line
}

func (cache *outcomeCache) appendLine(data []byte) error {
	if err := os.MkdirAll(filepath.Dir(cache.path), 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(cache.path, os.O_CREATE|os.O_APPEND|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	if err := lockfile.Lock(file); err != nil {
		return err
	}
	defer func() { _ = lockfile.Unlock(file) }()
	// A torn tail (a writer stopped mid-append, with no newline yet) must not merge with
	// this line: start on a fresh line after it. The check is made under the lock, on the
	// file as it is now, so it holds whatever another process appended meanwhile.
	if fileEndsWithoutNewline(file) {
		if _, err := file.Write([]byte{'\n'}); err != nil {
			return err
		}
	}
	if _, err := file.Write(data); err != nil {
		return err
	}
	return nil
}

// fileEndsWithoutNewline reports whether a non-empty file's last byte is not a newline.
func fileEndsWithoutNewline(file *os.File) bool {
	info, err := file.Stat()
	if err != nil || info.Size() == 0 {
		return false
	}
	last := make([]byte, 1)
	if _, err := file.ReadAt(last, info.Size()-1); err != nil {
		return false
	}
	return last[0] != '\n'
}

// rewrite writes the kept lines back as the whole file, under the cache file's flock. It is
// the standalone form of rewriteLocked: loadOutcomeCache holds the lock itself and calls
// rewriteLocked, so a load's read, snapshot and compaction are one critical section.
func (cache *outcomeCache) rewrite() error {
	if cache.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(cache.path), 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(cache.path, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	if err := lockfile.Lock(file); err != nil {
		return err
	}
	defer func() { _ = lockfile.Unlock(file) }()
	return cache.rewriteLocked(file)
}

// rewriteLocked compacts the cache file in place, under the caller's flock. It re-reads the
// file under that lock first and merges what it finds there ahead of this cache's snapshot,
// so a verdict another process appended after the snapshot was taken survives the
// compaction. The rewrite truncates and rewrites the same file rather than renaming a temp
// over it: a rename would leave a concurrent appender that opened the old file and is
// waiting on its lock writing to an unlinked inode, losing its line. In place, that
// appender waits for the same inode and appends right after. (A crash mid-rewrite leaves a
// truncated cache, whose kept lines the next load still reads — the cache is best-effort.)
func (cache *outcomeCache) rewriteLocked(file *os.File) error {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	content, err := io.ReadAll(file)
	if err != nil {
		return err
	}
	order, lines, _, err := parseCacheLines(content, cache.prefix)
	if err != nil {
		return err
	}
	for _, key := range cache.order {
		if _, seen := lines[key]; !seen {
			lines[key] = cache.lines[key]
			order = append(order, key)
		}
	}
	var buf bytes.Buffer
	for _, key := range order {
		data, err := json.Marshal(lines[key])
		if err != nil {
			return err
		}
		buf.Write(data)
		buf.WriteByte('\n')
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err := file.Truncate(0); err != nil {
		return err
	}
	if _, err := file.Write(buf.Bytes()); err != nil {
		return err
	}
	cache.order, cache.lines = order, lines
	return nil
}

var (
	globalCacheMu   sync.Mutex
	globalCacheGone = map[string]bool{}
)

// removeGlobalCache removes the old global <cache root>/formula-tex directory — one JSON file per
// formula, millions of them — in a background goroutine, at most once per cache root per process.
// The old format is never read again, and removing it must not block a conversion. The directory
// is renamed aside first (one atomic step, so the old path is gone at once) and only the renamed
// copy is removed: walking millions of files keeps the old name present until the very end. A
// renamed copy an earlier process left behind when it exited mid-delete is removed first, so the
// retry is not lost with that process.
func removeGlobalCache() {
	root := command.CacheRoot()
	globalCacheMu.Lock()
	if globalCacheGone[root] {
		globalCacheMu.Unlock()
		return
	}
	globalCacheGone[root] = true
	globalCacheMu.Unlock()
	go func() {
		if stale, err := filepath.Glob(filepath.Join(root, "formula-tex.removed.*")); err == nil {
			for _, path := range stale {
				_ = os.RemoveAll(path)
			}
		}
		old := filepath.Join(root, "formula-tex")
		aside := filepath.Join(root, fmt.Sprintf("formula-tex.removed.%d.%d", os.Getpid(), time.Now().UnixNano()))
		if err := os.Rename(old, aside); err != nil {
			return // already gone, or another process renamed it first
		}
		_ = os.RemoveAll(aside)
	}()
}

// resetCacheState forgets which cache roots had their global directory removed, for tests that
// point XDG_CACHE_HOME at a new directory in the same process.
func resetCacheState() {
	globalCacheMu.Lock()
	globalCacheGone = map[string]bool{}
	globalCacheMu.Unlock()
}
