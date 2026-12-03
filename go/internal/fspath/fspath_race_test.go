package fspath

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestConcurrentPathRules(t *testing.T) {
	directory := t.TempDir()
	target := filepath.Join(directory, "done.txt")
	inside := filepath.Join("root", "a", "b")
	var wait sync.WaitGroup
	for worker := range 8 {
		wait.Go(func() {
			for round := range 25 {
				if !Inside("root", inside) || !Within("root", "root") || Within("root", "other") {
					t.Error("Inside/Within disagreed with the prefix rule")
					return
				}
				if Relative("figures/café.pdf") != "figures/café.pdf" {
					t.Error("Relative changed a safe name")
					return
				}
				from := filepath.Join(directory, fmt.Sprintf("tmp-%d-%d", worker, round))
				if err := os.WriteFile(from, []byte(from), 0o644); err != nil {
					t.Errorf("WriteFile: %v", err)
					return
				}
				if err := Replace(from, target); err != nil {
					t.Errorf("Replace: %v", err)
					return
				}
			}
		})
	}
	wait.Wait()
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("shared target after concurrent Replace: %v", err)
	}
}

func TestRelativeRejectsTraversalAndControlBytes(t *testing.T) {
	for _, name := range []string{"", "/absolute", "a/../b", "a/./b", "a//b", "a/", `a\b`, "a\x00", "a\nb", "..", "."} {
		t.Run(fmt.Sprintf("%q", name), func(t *testing.T) {
			defer func() {
				if err, ok := recover().(error); !ok || err.Error() != "Unsafe logical artifact name" {
					t.Errorf("Relative(%q) panicked with %v", name, err)
				}
			}()
			Relative(name)
		})
	}
}
