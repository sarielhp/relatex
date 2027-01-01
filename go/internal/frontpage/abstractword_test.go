package frontpage

import (
	"maps"
	"slices"
	"testing"
)

// The word a class prints over the abstract, alone or run in; text that only starts with the word is none.
func TestAbstractWordOf(t *testing.T) {
	text := func(font int64, value string) AbstractSpan {
		return AbstractSpan{Type: "text", Text: value, Font: font}
	}
	rule, formula := AbstractSpan{Type: "rule"}, AbstractSpan{Type: "math"}
	for name, test := range map[string]struct {
		above, first []AbstractSpan
		want         AbstractWord
	}{
		"alone":                     {[]AbstractSpan{text(1, " Abstract")}, []AbstractSpan{text(2, "We count.")}, AbstractWord{Block: "above"}},
		"alone in capitals":         {[]AbstractSpan{text(1, "ABSTRACT")}, []AbstractSpan{text(1, "We count.")}, AbstractWord{Block: "above"}},
		"run in with a point":       {[]AbstractSpan{text(2, "Ann")}, []AbstractSpan{text(1, " Abstract."), text(2, " We "), text(1, "b")}, AbstractWord{"first", true}},
		"run in, the dash follows":  {nil, []AbstractSpan{text(1, "Abstract"), text(2, "—We"), text(1, "b")}, AbstractWord{"first", true}},
		"run in without a mark":     {nil, []AbstractSpan{text(1, "ABSTRACT"), text(2, " We count.")}, AbstractWord{"first", true}},
		"the word is text":          {nil, []AbstractSpan{text(1, "Abstract "), text(2, "nonsense"), text(1, " is a theory.")}, AbstractWord{}},
		"one font":                  {nil, []AbstractSpan{text(1, "Abstract."), text(1, " We count.")}, AbstractWord{}},
		"a formula follows":         {nil, []AbstractSpan{text(1, "Abstract "), formula, text(1, "-algebras")}, AbstractWord{}},
		"nothing follows":           {nil, []AbstractSpan{text(1, "Abstract")}, AbstractWord{}},
		"no word":                   {[]AbstractSpan{text(2, "Ann")}, []AbstractSpan{text(2, "We count.")}, AbstractWord{}},
		"a sentence above names it": {[]AbstractSpan{text(2, "Abstract of a talk")}, []AbstractSpan{text(2, "We count.")}, AbstractWord{}},
	} {
		blocks := map[string][]AbstractSpan{"above": test.above, "line": {rule}, "first": test.first}
		got := AbstractWordOf([]string{"above", "line", "first"}, []string{"first"}, func(id string) []AbstractSpan { return blocks[id] }, noHeading)
		if got != test.want {
			t.Errorf("%s: %+v, want %+v", name, got, test.want)
		}
	}
	if got := AbstractWordOf([]string{"a"}, nil, func(string) []AbstractSpan { return nil }, noHeading); got != (AbstractWord{}) {
		t.Errorf("no abstract: %+v", got)
	}
}

func noHeading(string) bool { return false }

// papers4/1079, papers5/1441 and twelve more of 160 papers: no abstract is typed, and nobody could move to the one that is printed.
func TestAbstractWordSetByHand(t *testing.T) {
	text := func(font int64, value string) []AbstractSpan {
		return []AbstractSpan{{Type: "text", Text: value, Font: font}}
	}
	word, rest := text(1, "Abstract"), text(2, "We count.")
	runIn := append(text(1, "Abstract."), rest...)
	formula := []AbstractSpan{{Type: "math"}, {Type: "text", Text: " is counted.", Font: 2}}
	for name, test := range map[string]struct {
		blocks   map[string][]AbstractSpan
		abstract []string
		want     AbstractWord
	}{
		"alone":                         {map[string][]AbstractSpan{"a": text(2, "Ann"), "b": word, "c": rest}, nil, AbstractWord{Block: "b"}},
		"over a formula":                {map[string][]AbstractSpan{"a": word, "b": formula}, nil, AbstractWord{Block: "a"}},
		"run in":                        {map[string][]AbstractSpan{"a": text(2, "Ann"), "b": runIn}, nil, AbstractWord{"b", true}},
		"behind a heading":              {map[string][]AbstractSpan{"a": text(2, "Ann"), "h": nil, "i": word, "j": rest}, nil, AbstractWord{}},
		"over nothing":                  {map[string][]AbstractSpan{"a": text(2, "Ann"), "b": word}, nil, AbstractWord{}},
		"over a heading":                {map[string][]AbstractSpan{"b": word, "h": nil, "i": rest}, nil, AbstractWord{}},
		"in a sentence":                 {map[string][]AbstractSpan{"a": text(1, "Abstract. We count."), "b": rest}, nil, AbstractWord{}},
		"typed as part of the abstract": {map[string][]AbstractSpan{"a": text(2, "Ann"), "b": word, "c": rest}, []string{"b", "c"}, AbstractWord{Block: "b"}},
	} {
		order := slices.Sorted(maps.Keys(test.blocks))
		got := AbstractWordOf(order, test.abstract, func(id string) []AbstractSpan { return test.blocks[id] }, func(id string) bool { return id == "h" })
		if got != test.want {
			t.Errorf("%s: %+v, want %+v", name, got, test.want)
		}
	}
}
