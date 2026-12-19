package core

import "testing"

// Before the front-matter construct installs its state, the Ctx reports no front matter.
func TestNoFrontMatterBeforeTheConstructInstallsIt(t *testing.T) {
	front := New(DocFacts{}, nil).Front
	if front.AbstractBlocks() != nil || front.FrontBlocks() != nil || front.AbstractBodySize() != 0 ||
		front.AbstractHeadingBlock() != "" || front.AbstractRunIn() || front.EmailLine("p1") || front.PrintsTitleOrAuthors() {
		t.Fatal("the default front matter is not empty")
	}
}

// A note is written once per pass: Mark records it, Reset forgets it.
func TestWrittenNotesPerPass(t *testing.T) {
	notes := New(DocFacts{}, nil).Notes
	if notes.Written("n1") {
		t.Fatal("a note was written before any")
	}
	notes.Mark("n1")
	if !notes.Written("n1") || notes.Written("n2") {
		t.Fatal("Mark recorded the wrong note")
	}
	notes.Reset()
	if notes.Written("n1") {
		t.Fatal("Reset kept a note")
	}
}
