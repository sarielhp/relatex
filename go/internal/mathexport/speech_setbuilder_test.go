package mathexport

import (
	"strings"
	"testing"
)

func TestSetBuilderGrouping(t *testing.T) {
	fence := func(text string) string {
		return `<mo lspace="0" rspace="0" stretchy="false">` + text + `</mo>`
	}
	bar := `<mo lspace="0.278em" rspace="0.278em" stretchy="false">|</mo>`
	colon := `<mo lspace="0.278em" rspace="0.278em">:</mo>`
	left := `<mi>a</mi><mo>+</mo><mi>b</mi>`
	right := `<mi>c</mi><mo>=</mo><mn>1</mn><mo>,</mo><mn>2</mn>`
	single := func(markup string) string {
		return strings.ReplaceAll(markup, `"`, "'")
	}
	grouped := func(separator string) string {
		return single("<mrow>" + fence("{") + "<mrow>" + left + "</mrow>" + separator + "<mrow>" + right + "</mrow>" + fence("}") + "</mrow>")
	}
	tests := []struct {
		name string
		body string
		want string
	}{
		{
			name: "bar",
			body: fence("{") + left + bar + right + fence("}"),
			want: grouped(single(bar)),
		},
		{
			name: "colon",
			body: fence("{") + left + colon + right + fence("}"),
			want: grouped(single(colon)),
		},
		{
			name: "one element on each side stays",
			body: fence("{") + `<mi>x</mi>` + bar + `<mi>y</mi>` + fence("}"),
			want: single("<mrow>" + fence("{") + "<mi>x</mi>" + bar + "<mi>y</mi>" + fence("}") + "</mrow>"),
		},
		{
			name: "no separator",
			body: fence("{") + `<mi>a</mi><mo>,</mo><mi>b</mi>` + fence("}"),
			want: single("<mrow>" + fence("{") + "<mi>a</mi><mo>,</mo><mi>b</mi>" + fence("}") + "</mrow>"),
		},
		{
			name: "two separators",
			body: fence("{") + left + bar + right + colon + `<mi>d</mi>` + fence("}"),
			want: single("<mrow>" + fence("{") + left + bar + right + colon + "<mi>d</mi>" + fence("}") + "</mrow>"),
		},
		{
			name: "absolute value",
			body: `<mo stretchy="false">|</mo><mi>x</mi><mo stretchy="false">|</mo>`,
			want: single(`<mo stretchy="false">|</mo><mi>x</mi><mo stretchy="false">|</mo>`),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := project(t, tt.body)
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
