package papersource

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/reading"
)

func probeSource(t *testing.T) *Source {
	t.Helper()
	return &Source{Root: filepath.Join("..", "..", ".."), directory: t.TempDir(), manifest: map[string]string{}}
}

func putArtifact(t *testing.T, s *Source, name, content string) {
	t.Helper()
	path := filepath.Join(s.directory, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	s.manifest[name] = digest([]byte(content))
}

func writeInventory(t *testing.T, s *Source) {
	t.Helper()
	object := make(map[string]any, len(s.manifest))
	for name, sha := range s.manifest {
		object[name] = sha
	}
	data, err := canonjson.Marshal(object)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.directory, "artifact-manifest.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	s.manifestBytes = data
}

func TestProbeRefusesMissingOrMalformedEvidence(t *testing.T) {
	s := probeSource(t)
	_, err := New(s.Root, filepath.Join(s.directory, "missing"), Options{}, nil)
	mustHavePrefix(t, err, "Invalid paper evidence: ")
	_, err = New(s.Root, s.directory, Options{}, nil)
	mustHavePrefix(t, err, "Invalid paper evidence: ")
	putArtifact(t, s, "selected-paper.json", `{`)
	writeInventory(t, s)
	_, err = New(s.Root, s.directory, Options{}, nil)
	mustHavePrefix(t, err, "Invalid paper evidence: decode json: ")
	putArtifact(t, s, "selected-paper.json", `{}`)
	writeInventory(t, s)
	_, err = New(s.Root, s.directory, Options{}, nil)
	exactRefusal(t, err, `Invalid paper evidence: key not found: "selected_main"`, false)
}

func TestProbeRefusesIdentityInventoryOrArchiveMismatch(t *testing.T) {
	for _, tc := range []struct {
		name, report, message string
	}{
		{"inventory", `{"id":"selected","results":{"control":{}}}`, "Paper identity or build inventory mismatch"},
		{"identity", `{"id":"other","results":{"control":{},"external":{}}}`, "Paper identity or build inventory mismatch"},
		{"archive", `{"id":"selected","results":{"control":{},"external":{}}}`, "Frozen paper ZIP mismatch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := probeSource(t)
			putArtifact(t, s, "selected-paper.json", `{"id":"selected","selected_main":"paper.tex","zip_sha256":"wrong"}`)
			putArtifact(t, s, "probe.json", tc.report)
			putArtifact(t, s, "input/files/paper.tex", "paper")
			putArtifact(t, s, "input/source.zip", "archive")
			writeInventory(t, s)
			_, err := New(s.Root, s.directory, Options{}, nil)
			exactRefusal(t, err, tc.message, false)
		})
	}
}

func TestArtifactPathRefusesInvalidPathsAndChangedFiles(t *testing.T) {
	s := probeSource(t)
	for _, name := range []string{"", "/absolute", ".", "../outside", "a/..", "a\\b", "a\x00b"} {
		_, err := s.artifactPath(name)
		exactRefusal(t, err, "Unsafe logical artifact name", false)
	}
	_, err := s.artifactPath("absent")
	exactRefusal(t, err, "Uninventoried artifact: absent", false)
	s.manifest["absent"] = "digest"
	if _, err = s.artifactPath("absent"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing inventoried file = %v", err)
	}
	putArtifact(t, s, "changed", "actual")
	s.manifest["changed"] = "expected"
	_, err = s.artifactPath("changed")
	exactRefusal(t, err, "Changed artifact: changed", false)
	s.manifest["directory"] = "expected"
	if err = os.Mkdir(filepath.Join(s.directory, "directory"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err = s.artifactPath("directory")
	mustHavePrefix(t, err, "read ")
}

func TestArtifactPathRefusesSymlinkOutsideProbe(t *testing.T) {
	s := probeSource(t)
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, []byte("paper"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(s.directory, "escape")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	s.manifest["escape"] = digest([]byte("paper"))
	_, err := s.artifactPath("escape")
	exactRefusal(t, err, "Artifact escapes immutable root", false)
}

func TestDocumentRefusesChangedInventory(t *testing.T) {
	s := probeSource(t)
	writeInventory(t, s)
	s.manifestBytes = []byte("previous inventory")
	_, err := s.Document()
	exactRefusal(t, err, "Paper artifact manifest changed during export", false)
}

const goodPassStage = `{"exit":0,"timeout":false,"signal":null}`

func externalBuild(t *testing.T) *Source {
	t.Helper()
	s := probeSource(t)
	s.job = "paper"
	s.report.Results = map[string]StrategyResult{"external": {Passes: 2, HasPasses: true}}
	putArtifact(t, s, "external/output/pass-1-stage.json", goodPassStage)
	putArtifact(t, s, "external/output/pass-2-stage.json", goodPassStage)
	putArtifact(t, s, "external/output/pass-1-state.json", `{"paper.aux":"`+digest([]byte("aux"))+`"}`)
	putArtifact(t, s, "external/output/pass-2-state.json", `{"paper.aux":"`+digest([]byte("aux"))+`"}`)
	putArtifact(t, s, "external/output/paper.aux", "aux")
	putArtifact(t, s, "external/output/pass-2.log", "")
	putArtifact(t, s, "external/output/paper.pdf", "%PDF-")
	return s
}

func TestBuildRefusals(t *testing.T) {
	for _, tc := range []struct {
		name, artifact, contents, message string
	}{
		{"nonzero exit", "pass-1-stage.json", `{"exit":1,"timeout":false,"signal":null}`, "Paper build stage failed"},
		{"noninteger exit", "pass-2-stage.json", `{"exit":"0","timeout":false,"signal":null}`, "Paper build stage failed"},
		{"timeout", "pass-2-stage.json", `{"exit":0,"timeout":true,"signal":null}`, "Paper build stage failed"},
		{"nonboolean timeout", "pass-2-stage.json", `{"exit":0,"timeout":0,"signal":null}`, "Paper build stage failed"},
		{"signal", "pass-2-stage.json", `{"exit":0,"timeout":false,"signal":9}`, "Paper build stage failed"},
		{"aux hash", "paper.aux", "different aux", "Paper final auxiliary hash mismatch"},
		{"rerun", "pass-2.log", "Rerun to get cross-references right", "Paper has unresolved references or rerun warnings"},
		{"PDF", "paper.pdf", "not a PDF", "Paper PDF missing or invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := externalBuild(t)
			putArtifact(t, s, "external/output/pass-1.log", "")
			putArtifact(t, s, "external/output/"+tc.artifact, tc.contents)
			_, err := s.verifyBuild("external")
			exactRefusal(t, err, tc.message, false)
		})
	}
}

func TestBuildRefusesMissingStrategyOrInvalidPassCount(t *testing.T) {
	s := externalBuild(t)
	_, err := s.verifyBuild("control")
	exactRefusal(t, err, `key not found: "control"`, true)
	for _, count := range []StrategyResult{{}, {Passes: 1, HasPasses: true}, {Passes: 6, HasPasses: true}} {
		s.report.Results["external"] = count
		_, err := s.verifyBuild("external")
		exactRefusal(t, err, "Invalid paper pass count", false)
	}
}

func TestDocumentRefusesInvalidPrintTree(t *testing.T) {
	s := probeSource(t)
	s.adapter = "external"
	s.stages = map[string][]PassStage{"external": {{}}}
	putArtifact(t, s, "external/output/pass-1.jsonl.tree.jsonl", "not json")
	writeInventory(t, s)
	_, err := s.Document()
	mustHavePrefix(t, err, "Invalid print tree: ")
}

func TestGlyphOwnersRefuseMalformedGlyphMap(t *testing.T) {
	s := probeSource(t)
	s.streamPath = "pass.jsonl"
	s.slotBlocks = map[reading.SlotKey]string{}
	putArtifact(t, s, "pass.jsonl.glyphs.jsonl", "not json")
	_, err := s.GlyphOwners(&paperdoc.Document{})
	mustHavePrefix(t, err, "Invalid glyph map: ")
	putArtifact(t, s, "pass.jsonl.glyphs.jsonl", `{"page":1,"glyphs":{"owner":[1],"text":["x"]}}`)
	_, err = s.GlyphOwners(&paperdoc.Document{})
	exactRefusal(t, err, "Glyph map columns differ in length", false)
}

func TestStreamRefusesFailedPassOrIdentityMismatch(t *testing.T) {
	s := probeSource(t)
	s.streamPath = "pass.jsonl"
	s.adapter, s.inputSHA = "external", "different"
	putArtifact(t, s, s.streamPath, `{"seq":1,"kind":"header","protocol":"0.6","collector":"0.6.3","attempt":"unit","pass":1,"input":"abc","engine":"test","adapter":"external"}`+"\n"+
		`{"seq":2,"kind":"end","records":2,"pages":1}`+"\n")
	_, err := s.loadAndInspectStream(PassStage{Exit: 1}, 1, nil, nil)
	exactRefusal(t, err, "Engine did not exit successfully", false)
	_, err = s.loadAndInspectStream(PassStage{}, 1, nil, nil)
	exactRefusal(t, err, "Paper stream identity mismatch", false)
}
