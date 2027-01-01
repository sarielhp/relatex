package collectbundle

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// FLSResult holds parsed records from a LuaLaTeX -recorder (.fls) file.
type FLSResult struct {
	PWD     string
	Inputs  []string
	Outputs []string
}

// FLSHashOptions controls how .fls INPUT paths are resolved and filtered when hashing dependencies.
type FLSHashOptions struct {
	// ProjectRoot is the canonical source tree directory (empty for archive inputs).
	ProjectRoot string
	// WorkingDir is the engine working directory corresponding to ProjectRoot.
	WorkingDir string
	// ProbeRoot is the ephemeral engine probe directory whose internal files (inject.tex,
	// _relatex_probe/*, texmf-cache/*) are fingerprinted by CollectorDigest rather than as
	// external .fls dependencies.
	ProbeRoot string
	// ExtraRoots are additional local directories whose recorded inputs are always hashed.
	ExtraRoots []string
	// IncludeExternal hashes readable local inputs outside system TeX Live trees.
	IncludeExternal bool
}

// ParseFLS reads a .fls recorder file safely, returning deduplicated sorted paths.
func ParseFLS(path string) (FLSResult, error) {
	file, err := os.Open(path)
	if err != nil {
		return FLSResult{}, fmt.Errorf("open recorder %s: %w", path, err)
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return FLSResult{}, fmt.Errorf("stat recorder %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return FLSResult{}, fmt.Errorf("recorder %s is not a regular file", path)
	}
	return ParseFLSReader(file)
}

// ParseFLSReader parses PWD, INPUT, and OUTPUT lines from a TeX -recorder stream.
// Malformed lines are skipped safely without panicking.
func ParseFLSReader(reader io.Reader) (FLSResult, error) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	seenIn := map[string]bool{}
	seenOut := map[string]bool{}
	var result FLSResult
	for scanner.Scan() {
		line := strings.TrimSpace(strings.TrimSuffix(scanner.Text(), "\r"))
		switch {
		case strings.HasPrefix(line, "PWD "):
			if pwd := strings.TrimSpace(strings.TrimPrefix(line, "PWD ")); pwd != "" && result.PWD == "" {
				result.PWD = pwd
			}
		case strings.HasPrefix(line, "INPUT "):
			recordFLSPath(strings.TrimPrefix(line, "INPUT "), seenIn, &result.Inputs)
		case strings.HasPrefix(line, "OUTPUT "):
			recordFLSPath(strings.TrimPrefix(line, "OUTPUT "), seenOut, &result.Outputs)
		}
	}
	if err := scanner.Err(); err != nil {
		return FLSResult{}, fmt.Errorf("scan recorder: %w", err)
	}
	sort.Strings(result.Inputs)
	sort.Strings(result.Outputs)
	return result, nil
}

func recordFLSPath(raw string, seen map[string]bool, target *[]string) {
	path := strings.TrimSpace(raw)
	if path == "" || seen[path] {
		return
	}
	seen[path] = true
	*target = append(*target, path)
}

// BuildRoots are the probe directory a build ran in and its copy of the paper's root, from the recorder's
// working directory: TeX runs in the main file's directory, which may lie below the copy's root
// (decision 093). False when the directory is no build's.
func BuildRoots(pwd string) (probe, working string, found bool) {
	slash := filepath.ToSlash(pwd)
	at := strings.LastIndex(slash+"/", "/external/working/")
	if at < 0 {
		return "", "", false
	}
	probe = filepath.FromSlash(slash[:at])
	return probe, filepath.Join(probe, "external", "working"), true
}

// HashFLSDependencies parses flsPaths and computes SHA-256 and byte size for every
// readable input file belonging to the project or local trees.
func HashFLSDependencies(flsPaths []string, opts FLSHashOptions) ([]Dependency, error) {
	projectRoot := cleanAbs(opts.ProjectRoot)
	workingDir := cleanAbs(opts.WorkingDir)
	probeRoot := cleanAbs(opts.ProbeRoot)
	extraRoots := cleanRoots(opts.ExtraRoots)
	hashed := map[string]Dependency{}
	for _, flsPath := range flsPaths {
		if err := collectFLSFile(flsPath, projectRoot, workingDir, probeRoot, extraRoots, opts.IncludeExternal, hashed); err != nil {
			return nil, err
		}
	}
	return sortedDependencies(hashed), nil
}

func cleanRoots(roots []string) []string {
	out := make([]string, 0, len(roots))
	for _, root := range roots {
		if cleaned := cleanAbs(root); cleaned != "" {
			out = append(out, cleaned)
		}
	}
	return out
}

func collectFLSFile(flsPath, projectRoot, workingDir, probeRoot string, extraRoots []string, includeExternal bool, hashed map[string]Dependency) error {
	parsed, err := ParseFLS(flsPath)
	if err != nil {
		return err
	}
	// The recorder may be of an earlier attempt whose build is used again: the copy it names, not the
	// probe sealed now, is where the recorded paths lie.
	buildProbe, copied, built := BuildRoots(parsed.PWD)
	if !built {
		buildProbe, copied = parsed.PWD, parsed.PWD
	}
	outputSet := make(map[string]bool, len(parsed.Outputs))
	for _, out := range parsed.Outputs {
		outputSet[resolveRecorderPath(out, parsed.PWD, workingDir)] = true
	}
	for _, raw := range parsed.Inputs {
		resolved := resolveRecorderPath(raw, parsed.PWD, workingDir)
		if resolved == "" || outputSet[resolved] {
			continue
		}
		candidate := mapToProjectRoot(resolved, workingDir, copied, projectRoot)
		if isEphemeralProbePath(candidate, probeRoot, buildProbe) {
			continue
		}
		if !shouldHashDependency(candidate, projectRoot, extraRoots, includeExternal) {
			continue
		}
		if _, exists := hashed[candidate]; exists {
			continue
		}
		dep, ok, err := hashFileDependency(candidate)
		if err != nil {
			return err
		}
		if ok {
			hashed[candidate] = dep
		}
	}
	return nil
}

func isEphemeralProbePath(path, probeRoot, buildProbe string) bool {
	if probeRoot != "" && isWithin(probeRoot, path) {
		return true
	}
	return buildProbe != "" && isWithin(cleanAbs(buildProbe), path)
}

func resolveRecorderPath(raw, pwd, workingDir string) string {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return ""
	}
	if filepath.IsAbs(cleaned) {
		return filepath.Clean(cleaned)
	}
	base := pwd
	if base == "" {
		base = workingDir
	}
	if base == "" {
		return ""
	}
	return filepath.Clean(filepath.Join(base, filepath.FromSlash(cleaned)))
}

// mapToProjectRoot maps a file read from the engine's temporary working copy back to the
// canonical source tree so edits to the author's files invalidate the cached bundle.
func mapToProjectRoot(resolved, workingDir, copied, projectRoot string) string {
	if projectRoot == "" {
		return resolved
	}
	if isWithin(projectRoot, resolved) {
		return resolved
	}
	for _, base := range []string{workingDir, copied} {
		if base == "" || !isWithin(base, resolved) {
			continue
		}
		rel, err := filepath.Rel(base, resolved)
		if err != nil || rel == "." {
			continue
		}
		mapped := filepath.Join(projectRoot, rel)
		if info, statErr := os.Stat(mapped); statErr == nil && info.Mode().IsRegular() {
			return mapped
		}
	}
	return resolved
}

func shouldHashDependency(path, projectRoot string, extraRoots []string, includeExternal bool) bool {
	if projectRoot != "" && isWithin(projectRoot, path) {
		return true
	}
	for _, root := range extraRoots {
		if isWithin(root, path) {
			return true
		}
	}
	if !includeExternal {
		return false
	}
	return !IsSystemTeXPath(path)
}

// IsSystemTeXPath is whether a file belongs to an installed TeX tree or the system, not to the author.
func IsSystemTeXPath(path string) bool {
	slash := filepath.ToSlash(path)
	for _, prefix := range []string{"/usr/", "/lib/", "/lib64/", "/opt/texlive/", "/etc/texmf/"} {
		if strings.HasPrefix(slash, prefix) {
			return true
		}
	}
	return strings.Contains(slash, "/texmf-dist/") || strings.Contains(slash, "/.texlive")
}

func hashFileDependency(path string) (Dependency, bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Dependency{}, false, nil
		}
		return Dependency{}, false, fmt.Errorf("stat dependency %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return Dependency{}, false, nil
	}
	sum, size, err := fileSHA256(path)
	if err != nil {
		return Dependency{}, false, err
	}
	return Dependency{Path: path, SHA256: sum, Size: size}, true, nil
}

// DependenciesMatch verifies that every recorded dependency still exists on disk with
// identical byte size and SHA-256 digest.
func DependenciesMatch(deps []Dependency) (bool, string) {
	for _, dep := range deps {
		info, err := os.Stat(dep.Path)
		if err != nil {
			return false, "dependency unavailable: " + dep.Path
		}
		if !info.Mode().IsRegular() {
			return false, "dependency is not a regular file: " + dep.Path
		}
		if info.Size() != dep.Size {
			return false, "dependency size changed: " + dep.Path
		}
		sum, _, err := fileSHA256(dep.Path)
		if err != nil {
			return false, "dependency unreadable: " + dep.Path
		}
		if sum != dep.SHA256 {
			return false, "dependency hash changed: " + dep.Path
		}
	}
	return true, ""
}

func sortedDependencies(hashed map[string]Dependency) []Dependency {
	keys := slices.Sorted(maps.Keys(hashed))
	result := make([]Dependency, 0, len(keys))
	for _, k := range keys {
		result = append(result, hashed[k])
	}
	return result
}

func cleanAbs(path string) string {
	if path == "" {
		return ""
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return filepath.Clean(resolved)
	}
	return filepath.Clean(abs)
}

func isWithin(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func fileSHA256(path string) (string, int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", 0, fmt.Errorf("open %s: %w", path, err)
	}
	defer func() { _ = file.Close() }()
	hasher := sha256.New()
	size, err := io.Copy(hasher, file)
	if err != nil {
		return "", 0, fmt.Errorf("hash %s: %w", path, err)
	}
	return hex.EncodeToString(hasher.Sum(nil)), size, nil
}
