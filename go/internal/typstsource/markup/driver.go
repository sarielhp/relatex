package markup

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/inline"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/typstsource/numbering"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/typstsource/typstmath"
)

// SupportDirectory holds a styled bibliography: bibliography.typ, bibstyle.typ and vendor/.
const SupportDirectory = "support"

// Anchor is a label placement in a pass: an anchor only.
const Anchor = "anchor"

// Marker stands for each non-text span of a marked text: offsets into it address spans.
const Marker = "\x00"

// WordPattern matches runs of letters and digits in front-matter words.
var WordPattern = regexp.MustCompile(`[\p{L}\p{N}]+`)

// TagPattern matches a parenthesised display tag.
var TagPattern = regexp.MustCompile(`\A[ \t\n\v\f\r]*\((.+)\)[ \t\n\v\f\r]*\z`)

// URLText matches a URL shown as link text.
var URLText = regexp.MustCompile(`\A[a-z]+://[^ \t\n\v\f\r]+\z`)

// JoinPresent joins the non-empty parts with separator.
func JoinPresent(separator string, parts ...string) string {
	present := []string{}
	for _, part := range parts {
		if part != "" {
			present = append(present, part)
		}
	}
	return strings.Join(present, separator)
}

// ReqStr returns the string a pointer holds, failing a lookup when it is nil.
func ReqStr(value *string, name string) string {
	if value == nil {
		LookupFail(fmt.Sprintf("key not found: %q", name))
	}
	return *value
}

// WriteFile writes text to path, creating its directory.
func WriteFile(path, text string) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		stagefail.Fail("%v", err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		stagefail.Fail("%v", err)
	}
}

// IsTagText is a display's own text span holding its tag: "(54)" parenthesised, or a bare
// tag a \tag* printed without parentheses. A lone word or number is prose, not a tag.
func IsTagText(text string) bool {
	return TagPattern.MatchString(text) || BareTagText(text)
}

// BareTagText is a tag's printed text with no parentheses around it: one symbol, or letters
// and digits that are no numeral a counter pattern could print (4NLS_bare aside, a word
// like "and" is prose). Parentheses only when the recorded text carries them.
func BareTagText(text string) bool {
	if text == "" || strings.ContainsAny(text, " \t\n\v\f\r()[]{}") {
		return false
	}
	if typstmath.NumberText.MatchString(text) {
		return false
	}
	if len([]rune(text)) == 1 {
		return true
	}
	if _, ok := numbering.ParseNumber(text); ok {
		return false
	}
	return !slices.ContainsFunc([]rune(text), unicode.IsLetter) ||
		slices.ContainsFunc([]rune(text), unicode.IsDigit)
}

// LookupFail panics with a stage-failure lookup error.
func LookupFail(message string) {
	panic(stagefail.Failure{Message: message, Lookup: true})
}

// RecoverLoss extracts the message of a non-lookup stage failure.
func RecoverLoss(recovered any) (string, bool) {
	failure, ok := recovered.(stagefail.Failure)
	if !ok || failure.Lookup {
		return "", false
	}
	return failure.Message, true
}

// SemanticsUntitled reports whether the semantics marks the node untitled.
func SemanticsUntitled(s *paperdoc.Semantics) bool {
	return s != nil && s.Extra["untitled"] == true
}

// SemanticsCounterRegister returns the recorded counter register, if any.
func SemanticsCounterRegister(s *paperdoc.Semantics) (string, bool) {
	if s == nil {
		return "", false
	}
	if s.CounterRegister != nil {
		return strconv.FormatInt(*s.CounterRegister, 10), true
	}
	if value := s.Extra["counter_register"]; value != nil && value != false {
		return fmt.Sprint(value), true
	}
	return "", false
}

// IntOrExtraString returns an integer field or an extra JSON value as a string.
func IntOrExtraString(value *int64, extra map[string]any, key string) (string, bool) {
	if value != nil {
		return strconv.FormatInt(*value, 10), true
	}
	if raw := extra[key]; raw != nil && raw != false {
		return JSONToS(raw), true
	}
	return "", false
}

// SemanticsEntity returns the recorded entity, if any.
func SemanticsEntity(s *paperdoc.Semantics) (string, bool) {
	if s == nil {
		return "", false
	}
	return IntOrExtraString(s.Entity, s.Extra, "entity")
}

// JSONToS returns a JSON value as a string, leaving strings unchanged.
func JSONToS(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	}
	bytes, err := canonjson.Marshal(value)
	if err != nil {
		stagefail.Fail("%v", err)
	}
	return string(bytes)
}

// Marked is text with each non-text span as one marker character: offsets into it address spans.
func Marked(node *paperdoc.Node) string {
	var builder strings.Builder
	for _, span := range node.Content {
		if span.Type == "text" {
			builder.WriteString(ReqStr(span.Text, "text"))
		} else {
			builder.WriteString(Marker)
		}
	}
	return builder.String()
}

// WithText returns a copy of span with its text replaced.
func WithText(span *paperdoc.Span, text string) *paperdoc.Span {
	copied := *span
	copied.Text = &text
	return &copied
}

// DropText is the spans after the first count characters of marked.
func DropText(spans []*paperdoc.Span, count int) []*paperdoc.Span {
	if count <= 0 {
		return spans
	}
	result := []*paperdoc.Span{}
	for _, span := range spans {
		if count > 0 {
			length := 1
			if span.Type == "text" {
				length = strtext.Size(ReqStr(span.Text, "text"))
			}
			if length <= count {
				count -= length
				continue
			}
			span = WithText(span, strtext.From(ReqStr(span.Text, "text"), count))
			count = 0
		}
		result = append(result, span)
	}
	return result
}

// TakeText is the spans of the first count characters of marked.
func TakeText(spans []*paperdoc.Span, count int) []*paperdoc.Span {
	result := []*paperdoc.Span{}
	for _, span := range spans {
		if count <= 0 {
			break
		}
		if span.Type == "text" {
			text := ReqStr(span.Text, "text")
			result = append(result, WithText(span, strtext.Prefix(text, count)))
			count -= strtext.Size(text)
			continue
		}
		result = append(result, span)
		count--
	}
	return result
}

// SpokenText is a text span's text, or for a glyph with no character but a name (marvosym's
// Tumbler) the name in brackets in place of U+FFFD.
func SpokenText(span *paperdoc.Span) string {
	if span.GlyphName != nil {
		return "[" + inline.GlyphLabel(*span.GlyphName) + "]"
	}
	return ReqStr(span.Text, "text")
}

// InkPattern matches an rgb hex colour recorded as ink.
var InkPattern = regexp.MustCompile(`\A#[0-9a-fA-F]{3,8}\z`)

// SpanInk is a recorded ink worth printing, "" for none or the default black. Only a hex
// ink is taken: anything else would not compile as an rgb() the reader can trust.
func SpanInk(value string) string {
	if !InkPattern.MatchString(value) || strings.EqualFold(value, "#000000") {
		return ""
	}
	return value
}

// Plain is the text of a node's text spans, joined.
func Plain(node *paperdoc.Node) string {
	var builder strings.Builder
	for _, span := range node.Content {
		if span.Type == "text" {
			builder.WriteString(ReqStr(span.Text, "text"))
		}
	}
	return builder.String()
}

// Object is the JSON value as an object; anything else fails the export.
func Object(v any) map[string]any {
	m, ok := v.(map[string]any)
	if !ok {
		stagefail.Fail("expected an object, got %T", v)
	}
	return m
}

// Field is the object's key; a missing key fails the export as a lookup.
func Field(m map[string]any, key string) any {
	v, ok := m[key]
	if !ok {
		stagefail.LookupFail(key)
	}
	return v
}
