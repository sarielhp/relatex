package confusables

import (
	"sync"
	"testing"
)

func TestConcurrentSkeletonAndConfusableLookups(t *testing.T) {
	inputs := []string{
		"", "hello", "l", "1", "а", "аpple", "ρ", "p", "𝐀", "A",
		"é", "e\u0301", "★", "a★b", "ﬁle", "file",
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 100 {
				for _, text := range inputs {
					first := Skeleton(text)
					if second := Skeleton(text); second != first {
						t.Errorf("Skeleton(%q) changed from %q to %q", text, first, second)
						return
					}
					if !Confusable(text, text) {
						t.Errorf("%q is not confusable with itself", text)
						return
					}
				}
				for _, pair := range [][2]string{{"а", "a"}, {"ρ", "p"}, {"1", "l"}, {"𝐀", "A"}, {"é", "e\u0301"}, {"ﬁle", "file"}} {
					if !Confusable(pair[0], pair[1]) {
						t.Errorf("%q and %q are not confusable", pair[0], pair[1])
						return
					}
				}
				if Confusable("abc", "xyz") {
					t.Error("distinct strings share a skeleton")
					return
				}
			}
		})
	}
	wg.Wait()
}

func TestSkeletonBoundaryStrings(t *testing.T) {
	if got := Skeleton(""); got != "" {
		t.Errorf("Skeleton(\"\") = %q", got)
	}
	if got := Skeleton(" "); got != " " {
		t.Errorf("Skeleton(space) = %q", got)
	}
	if !Confusable("", "") || Confusable("", "a") {
		t.Error("empty-string confusability is wrong")
	}
	// Combining marks compare by their composed and decomposed spellings.
	if !Confusable("e\u0301", "é") || !Confusable("A\u030A", "Å") {
		t.Error("combining marks are not normalized")
	}
	// Non-ASCII letters the table maps to ASCII are confusable; ones it does not keep their form.
	if !Confusable("а", "a") || !Confusable("ρ", "p") {
		t.Error("a mapped non-ASCII letter is not confusable with its prototype")
	}
	if Confusable("★", "☆") {
		t.Error("unrelated symbols are confusable")
	}
	if got := Skeleton("★"); got != "★" {
		t.Errorf("Skeleton(★) = %q", got)
	}
}
