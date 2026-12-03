package roles

import (
	"slices"
	"testing"
)

func TestDocumentsKeepTheRegistryOrder(t *testing.T) {
	containers := Documents("container")
	if len(containers) == 0 || containers[0] != "document" {
		t.Fatalf("the validators drop the first container, which must be document: %v", containers)
	}
	if !slices.Contains(Documents("block"), "paragraph") {
		t.Fatalf("paragraph is no document block: %v", Documents("block"))
	}
}

func TestBlockAsMapsAContextToItsDocumentBlock(t *testing.T) {
	for kind, want := range map[string]string{"section": "heading", "theorem": "paragraph", "footnote": "paragraph",
		"paragraph": "paragraph", "display_math": "display_math", "unknown": "unknown"} {
		if got := BlockAs(kind); got != want {
			t.Errorf("BlockAs(%q) = %q, want %q", kind, got, want)
		}
	}
}

func TestEveryContainerHasAnOutputForm(t *testing.T) {
	for _, role := range All {
		if role.Document != "container" {
			continue
		}
		if role.HTML == "" || role.Markdown == "" || role.Typst == "" || role.TypstSource == "" {
			t.Errorf("%s: a container needs a form in every output: %+v", role.Name, role)
		}
	}
	if _, ok := Lookup("no such role"); ok {
		t.Error("Lookup found an unknown role")
	}
}
