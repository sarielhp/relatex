package paperdoc

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/sarielhp/relatex/internal/diagnostics"
)

// raceBuildInput is one independent, minimal verified reading for a concurrent build.
func raceBuildInput(profile map[string]any, root string) BuildInput {
	text := "Hello world"
	nodes := []*structureNodeIn{{id: 0, role: "document", content: []structureItemIn{{block: new("b1")}}}}
	blocks := []*blockIn{{id: "b1", kind: "paragraph", entity: 1, content: []*spanIn{{kind: "text", text: &text}}}}
	return BuildInput{Root: root, Identity: Identity{ID: new("doc:race"), InputSHA256: strings.Repeat("a", 64)},
		Reading:       &readingIn{verified: true, notesVerified: true, structure: &structureIn{verified: true, nodes: nodes}, blocks: blocks},
		MathRetention: MathRetentionIn{Status: "verified"},
		Diagnostics:   diagnostics.New(profile, nil, false)}
}

// raceCheck refuses a malformed record, including the stage failures FromMap raises.
func raceCheck(bad map[string]any, root string) (err error) {
	defer func() {
		if raised := recover(); raised != nil {
			err = fmt.Errorf("%v", raised)
		}
	}()
	return Check(FromMap(bad), root)
}

var raceBadDocuments = []map[string]any{{}, {"schema_version": "paper-0.1", "nodes": map[string]any{}},
	{"schema_version": "paper-0.1", "nodes": map[string]any{"x": "not a node"}}}

// TestConcurrentBuildAndValidateIndependent: independent readings and malformed records are
// built, validated and refused side by side without mixing documents or diagnostics.
func TestConcurrentBuildAndValidateIndependent(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	profile, err := diagnostics.LoadProfile(root)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for worker := range 8 {
		wg.Go(func() {
			for step := range 10 {
				doc, err := BuildTyped(raceBuildInput(profile, root))
				if err != nil {
					t.Errorf("BuildTyped: %v", err)
					return
				}
				if err := ValidateTyped(doc); err != nil {
					t.Errorf("ValidateTyped: %v", err)
					return
				}
				if err := Check(doc, root); err != nil {
					t.Errorf("Check: %v", err)
					return
				}
				bad := raceBadDocuments[(worker+step)%len(raceBadDocuments)]
				if err := raceCheck(bad, root); err == nil {
					t.Errorf("Check accepted malformed record %v", bad)
					return
				}
			}
		})
	}
	wg.Wait()
}

// TestCheckReadsEachCallersRoot: a check validates against the root its caller names, and a
// concurrent check with another root never sees its contracts.
func TestCheckReadsEachCallersRoot(t *testing.T) {
	input := exampleBuildInput(t)
	input.Identity.ID = new("paper")
	doc, err := BuildTyped(input)
	if err != nil {
		t.Fatal(err)
	}
	missing := t.TempDir()
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if err := Check(doc, input.Root); err != nil {
				t.Errorf("Check with the repository root: %v", err)
			}
			if err := Check(doc, missing); err == nil {
				t.Error("Check accepted a root without the schemas")
			}
		})
	}
	wg.Wait()
}
