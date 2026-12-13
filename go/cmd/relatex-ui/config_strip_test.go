package main

import "testing"

func TestStripJSONCComments(t *testing.T) {
	cases := map[string]string{
		"{\"a\": 1} // note\n":            "{\"a\": 1} \n",
		"{/* x */\"a\": \"// kept\"}":     "{\"a\": \"// kept\"}",
		"{\"q\": \"say \\\"/*hi*/\\\"\"}": "{\"q\": \"say \\\"/*hi*/\\\"\"}",
		"\"open":                          "\"open",
		"// only":                         "",
	}
	for in, want := range cases {
		if got := string(stripJSONCComments([]byte(in))); got != want {
			t.Errorf("stripJSONCComments(%q) = %q, want %q", in, got, want)
		}
	}
}
