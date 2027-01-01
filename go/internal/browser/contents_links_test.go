package browser

import (
	"strings"
	"testing"
)

// An entry of the printed contents reads back as the paragraph's spans, and leads to the one heading with its words.
func TestAContentsLinkLeadsToTheHeadingWithItsWords(t *testing.T) {
	const page = `<p id="e" data-block="paragraph"><a data-contents-link href="#h"><span data-kind="text">1 Intro</span></a><span data-kind="text"> 2</span></p>` +
		`<p id="f" data-block="paragraph"><a data-contents-link href="#r"><span data-kind="text">1.1. Sheaves 3</span></a></p>` +
		`<h2 id="h" data-block="heading"><span data-kind="text">1 Intro</span></h2>` +
		`<p id="r" data-block="paragraph"><span class="runin-heading" role="heading" aria-level="3"><span data-kind="text">1.1. Sheaves.</span></span><span data-kind="text"> Text.</span></p>`
	inventory := strings.TrimSuffix(strings.TrimSpace(script(repositoryRoot(t), "browser_inventory.js")), ";")
	read := func(change string) string {
		text := longPage(t, page, `(() => { `+change+`
			try { return JSON.stringify(`+inventory+`); } catch (error) { return error.message; }
		})()`)[0].(string)
		if !strings.HasPrefix(text, "{") {
			return text
		}
		facts := readDOM(decoded(t, text).Plain())
		if message := failure(func() { verifyContentsLinks(facts) }); message != "" {
			return message
		}
		var found []string
		for _, block := range facts.blocks.list()[:2] {
			for _, content := range asListVal(asMap(block)["content"]) {
				found = append(found, fetchString(asMap(content), "text"))
			}
		}
		return strings.Join(found, "|")
	}
	if got := read(""); got != "1 Intro| 2|1.1. Sheaves 3" {
		t.Errorf("contents entries read back as %s", got)
	}
	for name, change := range map[string]string{
		"another heading":     `document.querySelector('a[href="#h"]').href = '#r';`,
		"nothing":             `document.querySelector('a[href="#h"]').href = '#none';`,
		"one of two headings": `document.querySelector('main').append(document.querySelector('h2').cloneNode(true)); document.querySelector('main').lastElementChild.id = 'h9';`,
		"words before it":     `document.querySelector('#e').prepend('See ');`,
	} {
		if got := read(change); got != "Invalid link of a contents entry" {
			t.Errorf("%s: %s", name, got)
		}
	}
}

// The contents of a book stand in a file of their own, and its chapters in others: the entries are compared with the headings of
// them all.
func TestAContentsLinkLeadsToAnotherChapter(t *testing.T) {
	facts := func(links, titles string) *domSnapshot {
		return readDOM(decoded(t, `{"contentsLinks":[`+links+`],"contentsTitles":[`+titles+`]}`).Plain())
	}
	const entry = `{"href":"#s","words":["1.1sub3","1.1sub"]}`
	const first, second = `{"href":"#a","words":["references9","references"]}`, `{"href":"#b","words":["references15","references"]}`
	const both = `{"words":"references","places":["#a"]},{"words":"references","places":["#b"]}`
	for name, form := range map[string]struct {
		links, titles string
		right         bool
	}{
		"a chapter":                          {`{"href":"#s","words":["1sub3","1sub"]}`, `{"words":"chapter1sub","after":"1sub","places":["#s"]}`, true},
		"another chapter":                    {`{"href":"#t","words":["1sub3","1sub"]}`, `{"words":"chapter1sub","after":"1sub","places":["#s"]}`, false},
		"a chapter and a section":            {`{"href":"#s","words":["1sub3","1sub"]}`, `{"words":"chapter1sub","after":"1sub","places":["#s"]},{"words":"1sub","after":"","places":["#t"]}`, false},
		"an appendix without its letter":     {`{"href":"#t","words":["bsigns7","bsigns"]}`, `{"words":"appendixmore","after":"","places":["#s"]},{"words":"appendixsigns","after":"","places":["#t"]}`, true},
		"an appendix with another's letter":  {`{"href":"#t","words":["asigns7","asigns"]}`, `{"words":"appendixmore","after":"","places":["#s"]},{"words":"appendixsigns","after":"","places":["#t"]}`, false},
		"two with the same words":            {first + "," + second, both, true},
		"two with the same words, two lists": {first + "," + second + "," + first + "," + second, both, true},
		"exchanged":                          {second + "," + first, both, false},
		"one of the two":                     {first, both, false},
	} {
		if got := failure(func() { verifyContentsLinks(facts(form.links, form.titles)) }); (got == "") != form.right {
			t.Errorf("%s: %q", name, got)
		}
	}
	for titles, want := range map[string]string{
		`{"words":"1.1sub","places":["#s","#d"]}`:                                         "",
		`{"words":"1.2more","places":["#s"]}`:                                             "Invalid link of a contents entry",
		`{"words":"1.1sub","places":["#t"]}`:                                              "Invalid link of a contents entry",
		`{"words":"1.1sub","places":["#s","#d"]},{"words":"1.1sub","places":["#t","#d"]}`: "Invalid link of a contents entry",
		``: "Invalid link of a contents entry",
	} {
		if got := failure(func() { verifyContentsLinks(facts(entry, titles)) }); got != want {
			t.Errorf("%s: %q, want %q", titles, got, want)
		}
	}
}
