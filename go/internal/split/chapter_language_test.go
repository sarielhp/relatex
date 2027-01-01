package split

import (
	"strings"
	"testing"
)

func TestNonEnglishBookLanguage(t *testing.T) {
	page := strings.Replace(bookPage, `<html lang="en">`, `<html lang="de-AT">`, 1)
	page = strings.Replace(page, `<p role="status">`, `<header lang="en"><p role="status">`, 1)
	page = strings.Replace(page, `<main id="main">`, `</header><main id="main">`, 1)
	files, reason := Write(bookDocument(bookCounters), page)
	if len(files) < 3 {
		t.Fatalf("missing contents, front matter or preface: %s", reason)
	}
	for _, check := range []struct {
		index int
		want  string
	}{
		{0, `<h1 data-split-navigation="title" lang="de-AT">A Book</h1>`},
		{1, `aria-label="Chapter navigation" lang="en">`},
		{1, `aria-label="Chapter navigation, end of page" lang="en">`},
		{1, `<a href="index.html" rel="prev">Previous: Contents</a>`},
		{1, `<a href="preface.html" rel="next">Next: <span lang="de-AT">Preface</span></a>`},
		{2, `<a href="front.html" rel="prev">Previous: Front matter</a>`},
		{2, `<a href="index.html">Contents</a>`},
	} {
		if !strings.Contains(files[check.index].HTML, check.want) {
			t.Errorf("%s lacks %s", files[check.index].Name, check.want)
		}
	}
	english, reason := Write(bookDocument(bookCounters), strings.Replace(bookPage, `lang="en"`, `lang="EN-US"`, 1))
	if len(english) < 2 || !strings.Contains(english[1].HTML, `aria-label="Chapter navigation">`) || !strings.Contains(english[1].HTML, `rel="next">Next: Preface</a>`) {
		t.Errorf("English navigation changed: %s", reason)
	}
}
