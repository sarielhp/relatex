package cli

import (
	"slices"
	"testing"
)

// formatsOf is the formats a conversion makes for options as the command line left them.
func formatsOf(t *testing.T, options *convertOptions) []string {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	paper := t.TempDir()
	options.output = new(t.TempDir())
	applyUserConfig(options, paper)
	return options.formats
}

// A format flag selects the formats: --typst makes Typst alone, not Markdown and HTML as well; with
// none the configured formats apply; --format and flags together make exactly their union.
func TestFormatFlagsSelectTheFormats(t *testing.T) {
	configured := formatsOf(t, &convertOptions{})
	if !slices.Equal(configured, []string{"html", "epub", "markdown"}) {
		t.Fatalf("the configured formats are %v, want [html epub markdown]", configured)
	}
	for _, c := range []struct {
		name    string
		options *convertOptions
		want    []string
	}{
		{"typst", &convertOptions{extraFormats: []string{"typst-source"}}, []string{"typst-source"}},
		{"html and epub", &convertOptions{extraFormats: []string{"html", "epub"}}, []string{"html", "epub"}},
		{"pdf-ua", &convertOptions{extraFormats: []string{"pdf-ua"}}, []string{"pdf-ua"}},
		{"format list", &convertOptions{formats: []string{"json", "epub"}, formatsSet: true}, []string{"json", "epub"}},
		{"format list and flag", &convertOptions{formats: []string{"json"}, formatsSet: true, extraFormats: []string{"html"}}, []string{"json", "html"}},
	} {
		if got := formatsOf(t, c.options); !slices.Equal(got, c.want) {
			t.Errorf("%s: formats %v, want %v", c.name, got, c.want)
		}
	}
}
