package formulatex

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/lockfile"
)

// useProjectTemp points the cache root at a fresh XDG_CACHE_HOME (so the global directory removal
// has one to work on) and returns a fresh project directory.
func useProjectTemp(t *testing.T) string {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("RELATEX_CACHE_ROOT", "")
	resetCacheState()
	t.Cleanup(resetCacheState)
	return t.TempDir()
}

func verifiedOutcome(text string) result {
	return result{Status: "verified", Text: text, Environment: "equation"}
}

func cacheLines(t *testing.T, project string) []string {
	t.Helper()
	data, err := os.ReadFile(cacheFile(project))
	if err != nil {
		t.Fatal(err)
	}
	if len(data) == 0 {
		return nil
	}
	if data[len(data)-1] != '\n' {
		t.Fatalf("cache file does not end with a newline: %q", data)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

// TestOutcomeCacheRoundTripWithinProject: verdicts stored for a project are found by the next load
// of the same project, in <project>/_cache/formula-tex.jsonl, one JSON line per formula.
func TestOutcomeCacheRoundTripWithinProject(t *testing.T) {
	project := useProjectTemp(t)
	prefix := strings.Repeat("a", 64)
	cache, err := loadOutcomeCache(project, prefix)
	if err != nil {
		t.Fatal(err)
	}
	first, second := mathmlDigest("<math><mi>x</mi></math>"), mathmlDigest("<math><mi>y</mi></math>")
	if _, found := cache.lookup(first); found {
		t.Fatal("empty cache hit")
	}
	cache.store(first, verifiedOutcome("x"))
	cache.store(second, result{Status: "failed", Class: "differs"})

	reloaded, err := loadOutcomeCache(project, prefix)
	if err != nil {
		t.Fatal(err)
	}
	if got, found := reloaded.lookup(first); !found || got.Text != "x" || got.Environment != "equation" {
		t.Fatalf("round trip = %+v, %v", got, found)
	}
	if got, found := reloaded.lookup(second); !found || got.Class != "differs" {
		t.Fatalf("failed round trip = %+v, %v", got, found)
	}
	lines := cacheLines(t, project)
	if len(lines) != 2 || !strings.Contains(lines[0], `"p":"`+prefix[:16]+`"`) ||
		!strings.Contains(lines[0], `"k":"`+first+`"`) || !strings.Contains(lines[0], `"o":`) {
		t.Fatalf("cache lines = %q", lines)
	}
	// Another paper's project holds none of this paper's verdicts.
	other, err := loadOutcomeCache(t.TempDir(), prefix)
	if err != nil {
		t.Fatal(err)
	}
	if _, found := other.lookup(first); found {
		t.Fatal("another project's cache hit")
	}
}

// TestOutcomeCachePrefixChangeCompacts: loading with a new prefix drops the old prefix's lines and
// rewrites the file holding only the current prefix's lines.
func TestOutcomeCachePrefixChangeCompacts(t *testing.T) {
	project := useProjectTemp(t)
	oldPrefix, newPrefix := strings.Repeat("a", 64), strings.Repeat("b", 64)
	cache, err := loadOutcomeCache(project, oldPrefix)
	if err != nil {
		t.Fatal(err)
	}
	cache.store(mathmlDigest("<math><mi>x</mi></math>"), verifiedOutcome("x"))

	reloaded, err := loadOutcomeCache(project, newPrefix)
	if err != nil {
		t.Fatal(err)
	}
	if _, found := reloaded.lookup(mathmlDigest("<math><mi>x</mi></math>")); found {
		t.Fatal("old prefix hit under the new prefix")
	}
	if lines := cacheLines(t, project); len(lines) != 0 {
		t.Fatalf("compacted cache lines = %q, want none", lines)
	}
	reloaded.store(mathmlDigest("<math><mi>z</mi></math>"), verifiedOutcome("z"))
	lines := cacheLines(t, project)
	if len(lines) != 1 || !strings.Contains(lines[0], `"p":"`+newPrefix[:16]+`"`) {
		t.Fatalf("cache lines after the prefix change = %q", lines)
	}
}

// TestOutcomeCacheTornAndDuplicateLines: a torn last line (no trailing newline) and malformed or
// duplicate lines are skipped, and the file is rewritten compacted without them.
func TestOutcomeCacheTornAndDuplicateLines(t *testing.T) {
	project := useProjectTemp(t)
	prefix := strings.Repeat("c", 64)
	key := mathmlDigest("<math><mi>x</mi></math>")
	line := fmt.Sprintf(`{"p":%q,"k":%q,"o":{"status":"verified","text":"x"}}`, prefix[:16], key)
	torn := fmt.Sprintf(`{"p":%q,"k":%q,"o":{"status":"verified","text":"y"}}`, prefix[:16], mathmlDigest("<math><mi>y</mi></math>"))
	content := line + "\n" + line + "\nnot json\n" + torn // no trailing newline: torn
	if err := os.MkdirAll(filepath.Dir(cacheFile(project)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cacheFile(project), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cache, err := loadOutcomeCache(project, prefix)
	if err != nil {
		t.Fatal(err)
	}
	if got, found := cache.lookup(key); !found || got.Text != "x" {
		t.Fatalf("kept line = %+v, %v", got, found)
	}
	if _, found := cache.lookup(mathmlDigest("<math><mi>y</mi></math>")); found {
		t.Fatal("torn line was kept")
	}
	if lines := cacheLines(t, project); len(lines) != 1 || lines[0] != line {
		t.Fatalf("compacted lines = %q", lines)
	}
	// An append after the compaction starts on its own line and loads back.
	cache.store(mathmlDigest("<math><mi>y</mi></math>"), verifiedOutcome("y"))
	reloaded, err := loadOutcomeCache(project, prefix)
	if err != nil {
		t.Fatal(err)
	}
	if got, found := reloaded.lookup(mathmlDigest("<math><mi>y</mi></math>")); !found || got.Text != "y" {
		t.Fatalf("appended line = %+v, %v", got, found)
	}
}

// TestOutcomeCacheEmptyProjectStoresNothing: an empty project directory means no cache — nothing
// is read or written, and a stored verdict is not even kept in memory.
func TestOutcomeCacheEmptyProjectStoresNothing(t *testing.T) {
	useProjectTemp(t)
	cache, err := loadOutcomeCache("", strings.Repeat("d", 64))
	if err != nil {
		t.Fatal(err)
	}
	key := mathmlDigest("<math><mi>x</mi></math>")
	cache.store(key, verifiedOutcome("x"))
	if _, found := cache.lookup(key); found {
		t.Fatal("a cache that stores nothing answered a lookup")
	}
	if _, err := os.Stat(cacheFile("")); !os.IsNotExist(err) {
		t.Fatalf("stat of the empty project's cache file = %v", err)
	}
}

// TestGlobalFormulaCacheRemovedAndNotWritten: first use removes the old global
// <cache root>/formula-tex directory in the background, and no verdict is ever written there.
func TestGlobalFormulaCacheRemovedAndNotWritten(t *testing.T) {
	project := useProjectTemp(t)
	global := filepath.Join(command.CacheRoot(), "formula-tex")
	if err := os.MkdirAll(filepath.Join(global, "zz"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(global, "zz", "dummy.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	cache, err := loadOutcomeCache(project, strings.Repeat("e", 64))
	if err != nil {
		t.Fatal(err)
	}
	cache.store(mathmlDigest("<math><mi>x</mi></math>"), verifiedOutcome("x"))
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(global); os.IsNotExist(err) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("global cache directory %s still there", global)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if lines := cacheLines(t, project); len(lines) != 1 {
		t.Fatalf("project cache lines = %q, want the one stored verdict", lines)
	}
}

// TestOutcomeCacheCompactionKeepsAnAppendedLine: a verdict appended after one cache loaded its
// snapshot but before that cache compacts (a concurrent conversion of the same paper) survives
// the compaction, in the file and in the compacting cache's memory.
func TestOutcomeCacheCompactionKeepsAnAppendedLine(t *testing.T) {
	project := useProjectTemp(t)
	prefix := strings.Repeat("f", 64)
	first := mathmlDigest("<math><mi>x</mi></math>")
	second := mathmlDigest("<math><mi>y</mi></math>")
	cache, err := loadOutcomeCache(project, prefix)
	if err != nil {
		t.Fatal(err)
	}
	cache.store(first, verifiedOutcome("x"))
	// The concurrent conversion appends its verdict after cache loaded.
	other, err := loadOutcomeCache(project, prefix)
	if err != nil {
		t.Fatal(err)
	}
	other.store(second, verifiedOutcome("y"))
	if err := cache.rewrite(); err != nil {
		t.Fatal(err)
	}
	lines := cacheLines(t, project)
	if len(lines) != 2 {
		t.Fatalf("lines after compaction = %q, want both verdicts", lines)
	}
	if got, found := cache.lookup(second); !found || got.Text != "y" {
		t.Fatalf("appended verdict after compaction = %+v, %v", got, found)
	}
}

// TestOutcomeCacheTornTailAloneIsLeftForTheNextAppend: a torn last line on its own does not
// rewrite the file at load; the next append starts with a newline, so the torn fragment stays
// a line of its own and the appended verdict loads back.
func TestOutcomeCacheTornTailAloneIsLeftForTheNextAppend(t *testing.T) {
	project := useProjectTemp(t)
	prefix := strings.Repeat("g", 64)
	key := mathmlDigest("<math><mi>x</mi></math>")
	tornKey := mathmlDigest("<math><mi>y</mi></math>")
	line := fmt.Sprintf(`{"p":%q,"k":%q,"o":{"status":"verified","text":"x"}}`, prefix[:16], key)
	torn := fmt.Sprintf(`{"p":%q,"k":%q,"o":{"status":"verified","text":"y"}}`, prefix[:16], tornKey)
	content := line + "\n" + torn // no trailing newline: torn, and nothing else is wrong
	if err := os.MkdirAll(filepath.Dir(cacheFile(project)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cacheFile(project), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cache, err := loadOutcomeCache(project, prefix)
	if err != nil {
		t.Fatal(err)
	}
	if got, found := cache.lookup(key); !found || got.Text != "x" {
		t.Fatalf("kept line = %+v, %v", got, found)
	}
	if _, found := cache.lookup(tornKey); found {
		t.Fatal("torn line was kept")
	}
	if data, readErr := os.ReadFile(cacheFile(project)); readErr != nil || string(data) != content {
		t.Fatalf("a torn tail alone rewrote the file: %q, %v", data, readErr)
	}
	cache.store(tornKey, verifiedOutcome("y"))
	if data, readErr := os.ReadFile(cacheFile(project)); readErr != nil || !strings.Contains(string(data), torn+"\n{") {
		t.Fatalf("append after the torn tail = %q, %v", data, readErr)
	}
	reloaded, err := loadOutcomeCache(project, prefix)
	if err != nil {
		t.Fatal(err)
	}
	if got, found := reloaded.lookup(tornKey); !found || got.Text != "y" {
		t.Fatalf("appended line = %+v, %v", got, found)
	}
}

// TestOutcomeCacheLoadWaitsForTheFileLock: loading takes the cache file's flock before reading
// (and holds it through any compaction), so a verdict appended under the lock while a load is
// waiting is part of what the load reads, never overwritten by it.
func TestOutcomeCacheLoadWaitsForTheFileLock(t *testing.T) {
	project := useProjectTemp(t)
	prefix := strings.Repeat("h", 64)
	key := mathmlDigest("<math><mi>x</mi></math>")
	lateKey := mathmlDigest("<math><mi>y</mi></math>")
	cache, err := loadOutcomeCache(project, prefix)
	if err != nil {
		t.Fatal(err)
	}
	cache.store(key, verifiedOutcome("x"))
	file, err := os.OpenFile(cacheFile(project), os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if err := lockfile.Lock(file); err != nil {
		t.Fatal(err)
	}
	type loaded struct {
		cache *outcomeCache
		err   error
	}
	done := make(chan loaded, 1)
	go func() {
		got, loadErr := loadOutcomeCache(project, prefix)
		done <- loaded{got, loadErr}
	}()
	select {
	case <-done:
		t.Fatal("load returned while another holder had the lock")
	case <-time.After(300 * time.Millisecond):
	}
	late := fmt.Sprintf(`{"p":%q,"k":%q,"o":{"status":"verified","text":"y"}}`+"\n", prefix[:16], lateKey)
	if _, err := file.WriteAt([]byte(late), mustSize(t, file)); err != nil {
		t.Fatal(err)
	}
	if err := lockfile.Unlock(file); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case result := <-done:
		if result.err != nil {
			t.Fatal(result.err)
		}
		if got, found := result.cache.lookup(lateKey); !found || got.Text != "y" {
			t.Fatalf("verdict appended under the lock = %+v, %v", got, found)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("load never returned after the lock was released")
	}
}

func mustSize(t *testing.T, file *os.File) int64 {
	t.Helper()
	info, err := file.Stat()
	if err != nil {
		t.Fatal(err)
	}
	return info.Size()
}

// TestGlobalCacheRenamedAsideBeforeRemoval: the old global directory is renamed aside (one
// atomic step) before its copy is removed, so the path is gone at once even while removing
// the millions of files under the new name takes its time. A read-only subtree makes the
// removal of the renamed copy fail and stay, which is what tells the two orders apart.
func TestGlobalCacheRenamedAsideBeforeRemoval(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("a read-only subtree does not stay undeletable for root")
	}
	useProjectTemp(t)
	global := filepath.Join(command.CacheRoot(), "formula-tex")
	kept := filepath.Join(global, "keep")
	if err := os.MkdirAll(kept, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(kept, "dummy.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(kept, 0o500); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = os.Chmod(kept, 0o700)
		_ = os.RemoveAll(global)
		for _, leftover := range mustGlob(t, filepath.Join(command.CacheRoot(), "formula-tex.removed.*")) {
			_ = os.Chmod(filepath.Join(leftover, "keep"), 0o700)
			_ = os.RemoveAll(leftover)
		}
	}()
	removeGlobalCache()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(global); os.IsNotExist(err) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("global cache directory %s still there", global)
		}
		time.Sleep(20 * time.Millisecond)
	}
	leftovers := mustGlob(t, filepath.Join(command.CacheRoot(), "formula-tex.removed.*"))
	if len(leftovers) != 1 {
		t.Fatalf("renamed-aside copies = %v, want the one copy being removed", leftovers)
	}
	if _, err := os.Stat(filepath.Join(leftovers[0], "keep", "dummy.json")); err != nil {
		t.Fatalf("renamed copy lost its content: %v", err)
	}
}

// TestGlobalCacheRemovesStaleRemovedLeftovers: a formula-tex.removed.* directory left behind
// when an earlier process exited mid-delete is removed by the next removeGlobalCache call,
// even when there is no formula-tex directory left to rename.
func TestGlobalCacheRemovesStaleRemovedLeftovers(t *testing.T) {
	useProjectTemp(t)
	stale := filepath.Join(command.CacheRoot(), "formula-tex.removed.X")
	if err := os.MkdirAll(stale, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stale, "dummy.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	removeGlobalCache()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(stale); os.IsNotExist(err) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("stale removed cache directory %s still there", stale)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func mustGlob(t *testing.T, pattern string) []string {
	t.Helper()
	matches, err := filepath.Glob(pattern)
	if err != nil {
		t.Fatal(err)
	}
	return matches
}
