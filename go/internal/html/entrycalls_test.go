package html

import (
	"strings"
	"testing"
)

func entriesPaper(entries ...map[string]any) *Paper {
	nodes := map[string]any{"m": map[string]any{"mathml": `<math xmlns="http://www.w3.org/1998/Math/MathML"><mi>𝑝</mi></math>`}}
	rows := []any{}
	for index, entry := range entries {
		block := "b" + itoa(index+1)
		nodes[block] = map[string]any{"type": "paragraph", "content": entry["content"]}
		rows = append(rows, map[string]any{"id": int64(index + 1), "key": "key" + itoa(index+1), "number": entry["number"], "blocks": []any{block}})
	}
	return testPaper(map[string]any{"language": map[string]any{"tag": "en"}, "citations": map[string]any{"entries": rows, "links": []any{}}}, nodes)
}

func entry(number, text string) map[string]any {
	return map[string]any{"number": number, "content": []any{map[string]any{"type": "text", "text": text}}}
}

func TestEntryCalls(t *testing.T) {
	paper := entriesPaper(entry("12", "[12] Smith, J. On proofs."), entry("Munro, 2011", "Robert Munro. 2011. Subword models."), entry("", "[Bei87a] A. A. Beilinson, How to glue"),
		entry("", "Alard, C. & Lupton, R.H. 1998, ApJ, 503, 325"), entry("", "Bekki, K. 2007, PASA, 24, 21"), entry("", "Bekki, K. 2007, ApJ, 11, 3"),
		entry("", "—. 1999, ApJ, 517, 209"), entry("", "No year at all in this one"), entry("", ""), entry("", "Smith, J. (2015b). A title"),
		entry("", "Robertson P., Endl M., Henry G. W., Cochran W. D., MacQueen P. J., Williamson M. H., 2015, ApJ, 801, 79"))
	want := []string{"12", "Munro, 2011", "Bei87a", "Alard, C. & Lupton, R.H. 1998", "Bekki, K. 2007, PASA, 24, 21", "Bekki, K. 2007, ApJ, 11, 3",
		"—. 1999, ApJ, 517, 209", "No year at all in this one", "key9", "Smith, J. 2015b",
		"Robertson P., Endl M., Henry… 2015"}
	for index, call := range want {
		if got := paper.entryCalls()[int64(index+1)]; got != call {
			t.Errorf("entry %d is called %q, want %q", index+1, got, call)
		}
	}
}

// A work in the lists of two chapters is called by its label in both; two works with one label are told apart.
func TestEntryCallsOfChapterLists(t *testing.T) {
	paper := entriesPaper(entry("MR95", "[MR95] R. Motwani and P. Raghavan. Randomized Algorithms."),
		entry("MR95", "[MR95] R. Motwani and P. Raghavan. Randomized Algorithms."), entry("A", "[A] One thing."), entry("A", "[A] Another thing."))
	asMap(listOf(paper.doc.Citations["entries"])[1])["key"] = "key1"
	for index, want := range []string{"MR95", "MR95", "[A] One thing.", "[A] Another thing."} {
		if got := paper.entryCalls()[int64(index+1)]; got != want {
			t.Errorf("entry %d is called %q, want %q", index+1, got, want)
		}
	}
}

// A year alone says nothing in a list of links, nor does the letter of a second work of a year.
func TestYearCitationsAreNamedByTheirEntry(t *testing.T) {
	paper := entriesPaper(entry("Munro, 2011", "Robert Munro. 2011. Subword models."), entry("", "Morin J., et al., 2008b, MNRAS, 390, 567"))
	records := listOf(paper.doc.Citations["entries"])
	for _, row := range []struct {
		text, want string
		entry      int
	}{{"2011", `aria-label="Munro, 2011"`, 0}, {"2008b", `data-relatex-repeat="citation-excerpt" aria-label="Morin J., et al., 2008b"`, 1},
		{"b", `data-relatex-repeat="citation-excerpt" aria-label="Reference b: Morin J., et al., 2008b"`, 1}, {"Munro 2011", "", 0}, {"5011", "", 0}, {"B", "", 0}} {
		span := testSpan(map[string]any{"type": "text", "text": row.text})
		link := map[string]any{"number": asMap(records[row.entry])["number"]}
		if got := paper.labelName(span, link, asMap(records[row.entry])).attributes(); got != row.want {
			t.Errorf("%q: %s, want %s", row.text, got, row.want)
		}
	}
}

// The formulas of an entry are words of its name; the comma after the rule for the same author is not its start.
func TestEntryNamesHoldFormulas(t *testing.T) {
	content := []any{map[string]any{"type": "text", "text": "[3] , On "}, map[string]any{"type": "math", "node": "m"}, map[string]any{"type": "text", "text": "-adic groups"}}
	paper := entriesPaper(map[string]any{"number": "3", "content": content})
	if got := paper.labelledName(asMap(listOf(paper.doc.Citations["entries"])[0]), "3").name; got != "Reference 3: On p-adic groups" {
		t.Errorf("named %q", got)
	}
	rule := map[string]any{"type": "rule", "width_sp": 1828470, "height_sp": 26214, "depth_sp": 0}
	for want, rest := range map[string][]any{
		"Reference 3: same author and P. Doe, Rings":   {rule, map[string]any{"type": "text", "text": "and P. Doe, Rings"}},
		"Reference 3: same author, same author, Rings": {rule, map[string]any{"type": "text", "text": ", "}, rule, map[string]any{"type": "text", "text": ", Rings"}},
		"Reference 3: Rings with a line in them":       {map[string]any{"type": "text", "text": "Rings with "}, rule, map[string]any{"type": "text", "text": "a line in them"}},
	} {
		paper := entriesPaper(map[string]any{"number": "3", "content": append([]any{map[string]any{"type": "text", "text": "[3] "}}, rest...)})
		if got := paper.labelledName(asMap(listOf(paper.doc.Citations["entries"])[0]), "3").name; got != want {
			t.Errorf("named %q, want %q", got, want)
		}
	}
	if run := backlinkRun([]string{"7"}, "3"); !strings.Contains(run, `aria-label="Back to citation of reference 3"`) {
		t.Errorf("back link %s", run)
	}
}
