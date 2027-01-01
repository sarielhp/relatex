package browser

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestARaisedMarkIsTheScriptOfItsDocument(t *testing.T) {
	formula := func(inner string) string {
		return `{"id":"n","tree":{"tag":"math","attributes":{},"children":[{"tag":"mrow","attributes":{},"children":[` + inner + `]}]}}`
	}
	script := func(raised string) string {
		return formula(`{"tag":"msup","attributes":{},"children":[{"tag":"mrow","attributes":{},"children":[]},` + raised + `]}`)
	}
	const rise, small = `"style":"padding-top:0.363em;padding-inline-end:0.056em","voffset":"0.363em"`, `"displaystyle":"false","scriptlevel":"1"`
	mark := func(outer, inner, raised string) string {
		return formula(`{"tag":"mpadded","attributes":{` + outer + `},"children":[{"tag":"mstyle","attributes":{` + inner + `},"children":[` + raised + `]}]}`)
	}
	const one = `{"tag":"mn","attributes":{},"children":["1"]}`
	row := func(attribute string) string {
		return `{"tag":"mrow","attributes":{},"children":[` + one + `,{"tag":"mo","attributes":{` + attribute + `},"children":["∗"]}]}`
	}
	for name, pair := range map[string][2]string{
		"a number":     {mark(rise, small, one), script(one)},
		"a row":        {mark(rise, small, row(`"intent":"asterisk"`)), script(row(""))},
		"another rise": {mark(`"voffset":"3pt"`, small, one), mark(`"voffset":"3pt"`, small, one)},
		"more said":    {mark(rise+`,"width":"0"`, small, one), mark(rise+`,"width":"0"`, small, one)},
		"another size": {mark(rise, `"scriptlevel":"2"`, one), mark(rise, `"scriptlevel":"2"`, one)},
		"two parts":    {mark(rise, small, one+`,`+one), mark(rise, small, one+`,`+one)},
		"a power":      {script(row(`"intent":"asterisk"`)), script(row(`"intent":"asterisk"`))},
	} {
		var given, want any
		if json.Unmarshal([]byte(pair[0]), &given) != nil || json.Unmarshal([]byte(pair[1]), &want) != nil {
			t.Fatal(name)
		}
		if got := withoutMarkNames([]any{given})[0]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v\nwant %v", name, got, want)
		}
	}
}
