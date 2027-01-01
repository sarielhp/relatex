package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/collectbundle"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/papersource"
	"github.com/sarielhp/relatex/internal/pipeline"
)

func TestCollectCommandParseAndHelp(t *testing.T) {
	parsed, err := parseLine("collect", "paper.tex", "-o", "bundle", "--no-cache")
	if err != nil {
		t.Fatalf("parseLine failed: %v", err)
	}
	if !slices.Equal(parsed.path, []string{"collect"}) || !slices.Equal(parsed.words, []string{"paper.tex"}) {
		t.Fatalf("unexpected parse: path=%v words=%v", parsed.path, parsed.words)
	}
	status, stdout, stderr := run(t, "collect", "--help")
	if status != 0 || stderr != "" || !strings.Contains(stdout, "--no-cache") || !strings.Contains(stdout, "--output") ||
		!strings.Contains(stdout, "--archive") || !strings.Contains(stdout, ".rlx") {
		t.Fatalf("collect --help: status=%d stderr=%q stdout=%q", status, stderr, stdout)
	}
	status, stdout, stderr = run(t, "export", "--help")
	if status != 0 || stderr != "" || !strings.Contains(stdout, ".rlx") {
		t.Fatalf("export --help: status=%d stderr=%q stdout=%q", status, stderr, stdout)
	}
}

func TestCollectArchiveRequiresOutput(t *testing.T) {
	dir := t.TempDir()
	status, _, stderr := run(t, "collect", dir, "--archive", "--report")
	if status != 1 || !strings.Contains(stderr, "--archive requires --output") {
		t.Fatalf("collect --archive without -o: status=%d stderr=%q", status, stderr)
	}
}

func TestExportFormatListParsingAndInputDetection(t *testing.T) {
	formats, err := parseExportFormats("html,markdown,typst-source")
	if err != nil || !slices.Equal(formats, []string{"html", "markdown", "typst-source"}) {
		t.Fatalf("parseExportFormats = %v, err=%v", formats, err)
	}
	if _, err := parseExportFormats("html,gif"); err == nil {
		t.Fatal("expected error for invalid format in comma-separated list")
	}
	if _, err := parseExportFormats(","); err == nil {
		t.Fatal("expected error for empty format list")
	}
	tmp := t.TempDir()
	rlxFile := filepath.Join(tmp, "paper.rlx")
	jsonFile := filepath.Join(tmp, "document.json")
	jsonGzFile := filepath.Join(tmp, "document.json.gz")
	for _, p := range []string{rlxFile, jsonFile, jsonGzFile} {
		if writeErr := os.WriteFile(p, []byte{0x1f, 0x8b, 0, 0}, 0o644); writeErr != nil {
			t.Fatal(writeErr)
		}
	}
	if !isCollectorBundleInput(tmp) {
		t.Fatal("expected directory to be treated as CollectorBundle input")
	}
	if !isCollectorBundleInput(rlxFile) {
		t.Fatal("expected .rlx file to be treated as CollectorBundle input")
	}
	if isCollectorBundleInput(jsonFile) || isCollectorBundleInput(jsonGzFile) {
		t.Fatal("expected document.json[.gz] NOT to be treated as CollectorBundle input")
	}
	status, _, stderr := run(t, "export", jsonFile, "-o", filepath.Join(tmp, "out"), "--format", "html,markdown", "--report")
	if status != 1 || !strings.Contains(stderr, "multiple formats require") {
		t.Fatalf("multi-format on document.json: status=%d stderr=%q", status, stderr)
	}
}

func TestExportBundleRejectsInvalidDir(t *testing.T) {
	badBundle := t.TempDir()
	outDir := filepath.Join(t.TempDir(), "out")
	status, _, stderr := run(t, "export", badBundle, "-o", outDir, "--report")
	if status != 1 || !strings.Contains(stderr, "missing collector bundle manifest") {
		t.Fatalf("export invalid bundle dir: status=%d stderr=%q", status, stderr)
	}
}

func TestChooseBundleDirNoCacheIsTemporary(t *testing.T) {
	work := t.TempDir()
	cacheRoot := filepath.Join(t.TempDir(), "cb-cache")
	tmpDir, isTemp, err := chooseBundleDir(cacheRoot, "/paper", "main.tex", work, true)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	if !isTemp || !strings.HasPrefix(tmpDir, work) {
		t.Fatalf("no-cache dir = %q (temp=%v), want temp inside %q", tmpDir, isTemp, work)
	}
	cachedDir, isTemp2, err := chooseBundleDir(cacheRoot, "/paper", "main.tex", work, false)
	if err != nil {
		t.Fatal(err)
	}
	if isTemp2 || cachedDir != collectbundle.CacheDir(cacheRoot, "/paper", "main.tex") {
		t.Fatalf("cached dir = %q (temp=%v), unexpected", cachedDir, isTemp2)
	}
}

func TestShouldChainCollectExport(t *testing.T) {
	cases := []struct {
		name string
		opts *convertOptions
		want bool
	}{
		{"normal", &convertOptions{}, true},
		{"explicit_product", &convertOptions{product: new("/p")}, true},
		{"explicit_work", &convertOptions{work: new("/w")}, true},
		{"publish_true", &convertOptions{publish: new(true)}, true},
		{"custom_engine", &convertOptions{engine: "/custom/lualatex"}, true},
		{"products_only", &convertOptions{productsOnly: true}, false},
		{"resume", &convertOptions{resume: new("/attempt")}, false},
	}
	for _, tc := range cases {
		if got := shouldChainCollectExport(tc.opts); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestMergeCollectReportPreservesStagesAndCounts(t *testing.T) {
	b := &collectbundle.Bundle{Dir: "/cb", Manifest: collectbundle.Manifest{CollectorDigest: "dig123"}}
	opts := pipeline.Options{Input: "/paper", Engine: "/usr/bin/lualatex"}
	exportReport := ojson.Object{
		{"stages", []any{ojson.Object{{"layer", "reconcile"}, {"status", "complete"}}}},
		{"generation", ojson.Object{{"status", "complete"}}},
	}
	collectReport := ojson.Object{
		{"stages", []any{
			ojson.Object{{"layer", "input"}, {"status", "complete"}},
			ojson.Object{{"layer", "engine"}, {"status", "complete"}},
		}},
		{"engine_invocations", int64(2)},
		{"engine_cache", "miss"},
	}
	mergedMiss := mergeCollectReport(exportReport, collectReport, opts, b, "miss")
	stagesMiss, _ := mergedMiss.Get("stages").([]any)
	if len(stagesMiss) != 3 {
		t.Fatalf("miss merged stages len = %d, want 3", len(stagesMiss))
	}
	if mergedMiss.Get("engine_invocations") != int64(2) || mergedMiss.Get("engine_cache") != "miss" {
		t.Fatalf("miss engine stats wrong: %v", mergedMiss)
	}
	if mergedMiss.Get("input") != "/paper" || mergedMiss.Get("engine") != "/usr/bin/lualatex" {
		t.Fatalf("miss input/engine not restored: %v", mergedMiss)
	}
	mergedHit := mergeCollectReport(exportReport, nil, opts, b, "hit")
	stagesHit, _ := mergedHit.Get("stages").([]any)
	if len(stagesHit) != 3 {
		t.Fatalf("hit merged stages len = %d, want 3", len(stagesHit))
	}
	if mergedHit.Get("engine_invocations") != int64(0) || mergedHit.Get("engine_cache") != "hit" {
		t.Fatalf("hit engine stats wrong: %v", mergedHit)
	}
}

func TestAttachCollectLayersMovesAndSymlinks(t *testing.T) {
	// Miss path: moves 01-input and 02-engine and removes collectAttempt.
	exportDir := t.TempDir()
	collectDir := t.TempDir()
	probeDir := filepath.Join(collectDir, "layers", "02-engine", "source-probe-1")
	if err := os.MkdirAll(filepath.Join(collectDir, "layers", "01-input"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(probeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	lockPath := pipeline.AttemptLockPath(collectDir)
	if err := os.WriteFile(lockPath, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	attachCollectLayers(
		ojson.Object{{"directory", exportDir}},
		ojson.Object{{"directory", collectDir}},
		nil,
		"miss",
	)
	if _, err := os.Stat(filepath.Join(exportDir, "layers", "02-engine", "source-probe-1")); err != nil {
		t.Fatalf("expected moved probe dir: %v", err)
	}
	if _, err := os.Stat(collectDir); !os.IsNotExist(err) {
		t.Fatalf("expected collect dir cleaned up: %s", collectDir)
	}
	if _, err := os.Stat(lockPath); !os.IsNotExist(err) {
		t.Fatalf("expected orphan attempt lock cleaned up: %s", lockPath)
	}

	// Hit path: creates symlinks pointing to bundle.ArchiveDir() and bundle.ProbeDir().
	exportHit := t.TempDir()
	bundleDir := t.TempDir()
	bundleArch := filepath.Join(bundleDir, "archive")
	bundleProbe := filepath.Join(bundleDir, "probe")
	if err := os.MkdirAll(bundleArch, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(bundleProbe, 0o755); err != nil {
		t.Fatal(err)
	}
	b := &collectbundle.Bundle{Dir: bundleDir, Manifest: collectbundle.Manifest{ArchiveRel: "archive", ProbeRel: "probe"}}
	attachCollectLayers(ojson.Object{{"directory", exportHit}}, nil, b, "hit")
	archTarget, err := os.Readlink(filepath.Join(exportHit, "layers", "01-input"))
	if err != nil || archTarget != bundleArch {
		t.Fatalf("01-input symlink target = %q (err=%v), want %q", archTarget, err, bundleArch)
	}
	target, err := os.Readlink(filepath.Join(exportHit, "layers", "02-engine", "source-probe-bundle"))
	if err != nil || target != bundleProbe {
		t.Fatalf("02-engine symlink target = %q (err=%v), want %q", target, err, bundleProbe)
	}
}

func TestCollectExportRoundTripAndFLSInvalidation(t *testing.T) {
	if testing.Short() {
		t.Skip("live LuaLaTeX round-trip test skipped in -short mode")
	}
	if _, err := exec.LookPath(papersource.DefaultEngine()); err != nil {
		t.Skip("lualatex not available: " + err.Error())
	}
	if os.Getenv("RELATEX_COLLECT_ROUNDTRIP") != "1" {
		// Run in a clean subprocess so earlier tests invoking command.KillTree (e.g.
		// cli_extra_test.go's stopping.clean) do not leave command.Stopping() true.
		cmd := exec.Command(os.Args[0], "-test.run=^TestCollectExportRoundTripAndFLSInvalidation$")
		cmd.Env = append(os.Environ(), "RELATEX_COLLECT_ROUNDTRIP=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("round-trip subprocess failed: %v\n%s", err, out)
		}
		return
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("RELATEX_CACHE_ROOT", "")
	t.Setenv("RELATEX_PROJECTS_DIR", t.TempDir())
	t.Setenv("RELATEX_COLLECT_CACHE_DIR", t.TempDir())

	paperDir := t.TempDir()
	mainTex := filepath.Join(paperDir, "paper.tex")
	bodyTex := filepath.Join(paperDir, "body.tex")
	if err := os.WriteFile(mainTex, []byte("\\documentclass{article}\n\\begin{document}\n\\input{body}\n\\end{document}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bodyTex, []byte("AlphaMarkerText.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Explicit collect -> export round-trip.
	bundleDir := filepath.Join(t.TempDir(), "bundle")
	status, stdout, stderr := run(t, "collect", mainTex, "-o", bundleDir, "--hermetic", "--no-author-math", "--report")
	if status != 0 {
		t.Fatalf("collect failed: status=%d stderr=%s stdout=%s", status, stderr, stdout)
	}
	opened, err := collectbundle.OpenAndValidate(bundleDir)
	if err != nil {
		t.Fatalf("OpenAndValidate failed: %v", err)
	}
	if opened.Manifest.CollectorDigest == "" || opened.Manifest.SearchEnvHash == "" {
		t.Fatalf("missing collector_digest/search_env_hash in manifest: %+v", opened.Manifest)
	}
	outExplicit := filepath.Join(t.TempDir(), "export-out")
	status, stdout, stderr = run(t, "export", bundleDir, "-o", outExplicit, "--format", "html", "--no-layout", "--no-sync", "--report")
	if status != 0 && status != 3 {
		t.Fatalf("export bundle failed: status=%d stderr=%s stdout=%s", status, stderr, stdout)
	}
	htmlBytes, err := os.ReadFile(filepath.Join(outExplicit, "html", "index.html"))
	if err != nil || !strings.Contains(string(htmlBytes), "AlphaMarkerText") {
		t.Fatalf("export HTML missing AlphaMarkerText (err=%v)", err)
	}

	// 2. Chained convert: miss -> hit -> edit \input -> miss -> --no-cache.
	parseCache := func(t *testing.T, out string) string {
		t.Helper()
		var parsed map[string]any
		if decErr := json.Unmarshal([]byte(out), &parsed); decErr != nil {
			t.Fatalf("invalid JSON report: %v\n%s", decErr, out)
		}
		v, _ := parsed["bundle_cache"].(string)
		return v
	}
	out1 := filepath.Join(t.TempDir(), "c1")
	status, stdout, stderr = run(t, "convert", mainTex, "-o", out1, "--html", "--no-layout", "--no-sync", "--hermetic", "--no-author-math", "--report")
	if status != 0 && status != 3 {
		t.Fatalf("convert miss failed: status=%d stderr=%s", status, stderr)
	}
	if got := parseCache(t, stdout); got != "miss" {
		t.Fatalf("first convert bundle_cache = %q, want miss", got)
	}
	out2 := filepath.Join(t.TempDir(), "c2")
	status, stdout, stderr = run(t, "convert", mainTex, "-o", out2, "--html", "--no-layout", "--no-sync", "--hermetic", "--no-author-math", "--report")
	if status != 0 && status != 3 {
		t.Fatalf("convert hit failed: status=%d stderr=%s", status, stderr)
	}
	if got := parseCache(t, stdout); got != "hit" {
		t.Fatalf("second convert bundle_cache = %q, want hit", got)
	}
	var hitReport map[string]any
	_ = json.Unmarshal([]byte(stdout), &hitReport)
	if hitDir, _ := hitReport["directory"].(string); hitDir != "" {
		if _, statErr := os.Stat(filepath.Join(hitDir, "layers", "01-input")); statErr != nil {
			t.Fatalf("cache hit missing layers/01-input: %v", statErr)
		}
		if _, statErr := os.Stat(filepath.Join(hitDir, "layers", "02-engine", "source-probe-bundle")); statErr != nil {
			t.Fatalf("cache hit missing layers/02-engine/source-probe-bundle: %v", statErr)
		}
	}
	if writeErr := os.WriteFile(bodyTex, []byte("BetaMarkerText.\n"), 0o644); writeErr != nil {
		t.Fatal(writeErr)
	}
	out3 := filepath.Join(t.TempDir(), "c3")
	status, stdout, stderr = run(t, "convert", mainTex, "-o", out3, "--html", "--no-layout", "--no-sync", "--hermetic", "--no-author-math", "--report")
	if status != 0 && status != 3 {
		t.Fatalf("convert after edit failed: status=%d stderr=%s", status, stderr)
	}
	if got := parseCache(t, stdout); got != "miss" {
		t.Fatalf("convert after editing body.tex bundle_cache = %q, want miss", got)
	}
	html3, err := os.ReadFile(filepath.Join(out3, "html", "index.html"))
	if err != nil || !strings.Contains(string(html3), "BetaMarkerText") {
		t.Fatalf("post-edit HTML missing BetaMarkerText (err=%v)", err)
	}
	out4 := filepath.Join(t.TempDir(), "c4")
	status, stdout, stderr = run(t, "convert", mainTex, "-o", out4, "--html", "--no-layout", "--no-sync", "--hermetic", "--no-author-math", "--no-cache", "--report")
	if status != 0 && status != 3 {
		t.Fatalf("convert --no-cache failed: status=%d stderr=%s", status, stderr)
	}
	if got := parseCache(t, stdout); got != "disabled" {
		t.Fatalf("convert --no-cache bundle_cache = %q, want disabled", got)
	}
}

func TestCollectRLXArchiveAndZeroTeXExport(t *testing.T) {
	if testing.Short() {
		t.Skip("live LuaLaTeX .rlx zero-TeX round-trip test skipped in -short mode")
	}
	if os.Getenv("RELATEX_RLX_ZEROTEX_STAGE") == "export" {
		archivePath := os.Getenv("RELATEX_RLX_ARCHIVE")
		outDir := os.Getenv("RELATEX_RLX_OUT")
		status, stdout, stderr := run(t, "export", archivePath, "-o", outDir, "--format", "html,markdown,typst-source", "--report")
		if status != 0 && status != 3 {
			t.Fatalf("zero-TeX export failed: status=%d stderr=%s stdout=%s", status, stderr, stdout)
		}
		return
	}
	if _, err := exec.LookPath(papersource.DefaultEngine()); err != nil {
		t.Skip("lualatex not available: " + err.Error())
	}
	if os.Getenv("RELATEX_RLX_ZEROTEX_STAGE") != "collect" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestCollectRLXArchiveAndZeroTeXExport$")
		cmd.Env = append(os.Environ(), "RELATEX_RLX_ZEROTEX_STAGE=collect")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("rlx round-trip subprocess failed: %v\n%s", err, out)
		}
		return
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("RELATEX_CACHE_ROOT", "")
	t.Setenv("RELATEX_PROJECTS_DIR", t.TempDir())
	t.Setenv("RELATEX_COLLECT_CACHE_DIR", t.TempDir())

	paperDir := t.TempDir()
	mainTex := filepath.Join(paperDir, "paper.tex")
	bodyTex := filepath.Join(paperDir, "body.tex")
	if err := os.WriteFile(mainTex, []byte("\\documentclass{article}\n\\begin{document}\n\\input{body}\n\\end{document}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bodyTex, []byte("ZeroTeXMarker and inline math $x + y = z$.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	archivePath := filepath.Join(t.TempDir(), "paper.rlx")
	status, stdout, stderr := run(t, "collect", mainTex, "-o", archivePath, "--hermetic", "--report")
	if status != 0 {
		t.Fatalf("collect paper.rlx failed: status=%d stderr=%s stdout=%s", status, stderr, stdout)
	}
	var collectReport map[string]any
	if err := json.Unmarshal([]byte(stdout), &collectReport); err != nil {
		t.Fatalf("invalid collect JSON: %v\n%s", err, stdout)
	}
	if collectReport["archive"] != archivePath || collectReport["archive_sha256"] == "" {
		t.Fatalf("missing archive metadata in collect report: %v", collectReport)
	}

	if err := collectbundle.CheckDestination(archivePath, true); err != nil {
		t.Errorf("an earlier archive is refused: %v", err)
	}

	// Verify probe/math-verification.json is sealed inside the .rlx archive.
	unpacked, cleanup, err := collectbundle.OpenAny(archivePath, t.TempDir())
	if err != nil {
		t.Fatalf("OpenAny(paper.rlx) failed: %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(unpacked.ProbeDir(), papersource.MathVerificationFile)); statErr != nil {
		cleanup()
		t.Fatalf("sealed .rlx missing probe/%s: %v", papersource.MathVerificationFile, statErr)
	}
	cleanup()

	// Build a fakebin containing non-TeX helpers and a poison lualatex that fails if invoked.
	fakeBin := t.TempDir()
	sentinel := filepath.Join(t.TempDir(), "lualatex-called")
	poison := "#!/bin/sh\necho called > " + sentinel + "\nexit 99\n"
	if writeErr := os.WriteFile(filepath.Join(fakeBin, "lualatex"), []byte(poison), 0o755); writeErr != nil {
		t.Fatal(writeErr)
	}
	for _, helper := range []string{"mutool", "qpdf", "pdfinfo", "pdftoppm", "typst"} {
		if path, lookErr := exec.LookPath(helper); lookErr == nil {
			_ = os.Symlink(path, filepath.Join(fakeBin, helper))
		}
	}

	outDir := filepath.Join(t.TempDir(), "zero-tex-out")
	exportCmd := exec.Command(os.Args[0], "-test.run=^TestCollectRLXArchiveAndZeroTeXExport$")
	exportCmd.Env = append(os.Environ(),
		"RELATEX_RLX_ZEROTEX_STAGE=export",
		"RELATEX_RLX_ARCHIVE="+archivePath,
		"RELATEX_RLX_OUT="+outDir,
		"RELATEX_ENGINE=/nonexistent/lualatex",
		"PATH="+fakeBin,
	)
	if out, runErr := exportCmd.CombinedOutput(); runErr != nil {
		t.Fatalf("zero-TeX export subprocess failed: %v\n%s", runErr, out)
	}
	if _, statErr := os.Stat(sentinel); !os.IsNotExist(statErr) {
		t.Fatal("lualatex was invoked during zero-TeX export from paper.rlx!")
	}
	entries, _ := os.ReadDir(outDir)
	htmlBytes, err := os.ReadFile(filepath.Join(outDir, "html", "index.html"))
	if err != nil || !strings.Contains(string(htmlBytes), "ZeroTeXMarker") {
		t.Fatalf("zero-TeX HTML missing ZeroTeXMarker (err=%v, outDir entries=%v)", err, entries)
	}
	mdMatches, _ := filepath.Glob(filepath.Join(outDir, "markdown", "*.md"))
	if len(mdMatches) == 0 {
		t.Fatalf("zero-TeX export wrote no markdown file under %s", outDir)
	}
	typstMatches, _ := filepath.Glob(filepath.Join(outDir, "typst", "*.typ"))
	if len(typstMatches) == 0 {
		t.Fatalf("zero-TeX export wrote no typst file under %s", outDir)
	}

	// Verify unified convert with --product + --work + --hermetic + --publish.
	productDir := filepath.Join(t.TempDir(), "product")
	workDir := filepath.Join(productDir, "_work")
	status, stdout, stderr = run(t, "convert", mainTex, "--product", productDir, "--work", workDir, "--html", "--hermetic", "--publish", "--report")
	if status != 0 && status != 3 {
		t.Fatalf("unified convert failed: status=%d stderr=%s stdout=%s", status, stderr, stdout)
	}
	var convReport map[string]any
	if err := json.Unmarshal([]byte(stdout), &convReport); err != nil {
		t.Fatalf("invalid convert JSON: %v\n%s", err, stdout)
	}
	if _, err := os.Stat(filepath.Join(paperDir, "paper.pdf")); err != nil {
		t.Fatalf("--publish did not write paper.pdf beside main .tex: %v", err)
	}
	stages, _ := convReport["stages"].([]any)
	names := make([]string, 0, len(stages))
	for _, s := range stages {
		if row, ok := s.(map[string]any); ok {
			if name, ok := row["layer"].(string); ok {
				names = append(names, name)
			}
		}
	}
	for _, want := range []string{"input", "engine", "reconcile", "export", "publish"} {
		if !slices.Contains(names, want) {
			t.Fatalf("unified convert stages = %v, missing %q", names, want)
		}
	}
}
