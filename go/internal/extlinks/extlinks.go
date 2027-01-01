// Package extlinks is the Go port of Relatex::PaperExternalLinks' paper side: external links
// bound to executed nodes, independently of front matter (the record catalog is package
// links).
//
// It is in the model layer (decision 102): paperdoc projects and validates the link graph with
// it, and the outputs read the links (Descriptors, Resolve) here.
package extlinks

import (
	"errors"
	"maps"
	"regexp"
	"strings"

	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/links"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// Version is PaperExternalLinks::VERSION.
const Version = "external-links-1"

// Field is PaperExternalLinks::FIELD.
const Field = "external_link"

var nodeID = regexp.MustCompile(`\An-[0-9a-f]{64}\z`)

// LinkItem is one entry in the external-link graph's items map.
type LinkItem struct {
	Href   string
	Native int64
}

// Graph is a document's external_links section.
type Graph struct {
	SchemaVersion string
	Items         map[string]LinkItem
}

// Clone returns a copy of g so callers cannot mutate the owner's map.
func (g *Graph) Clone() *Graph {
	if g == nil {
		return nil
	}
	return &Graph{SchemaVersion: g.SchemaVersion, Items: maps.Clone(g.Items)}
}

// Href returns the recorded href for id, if present.
func (g *Graph) Href(id string) (string, bool) {
	if g == nil || g.Items == nil {
		return "", false
	}
	item, ok := g.Items[id]
	return item.Href, ok
}

// Hrefs returns a map from each external link id to its non-empty href.
func (g *Graph) Hrefs() map[string]string {
	out := map[string]string{}
	if g == nil {
		return out
	}
	for id, item := range g.Items {
		if item.Href != "" {
			out[id] = item.Href
		}
	}
	return out
}

// LinkedSpan is one inline span that carries an external link, for typed validation.
type LinkedSpan struct {
	LinkID          string
	SpanType        string
	HasCitationLink bool
	Source          string
	WidthSP         int64
	HeightSP        int64
}

type linkError string

func (e linkError) Error() string { return string(e) }

// ValidateGraph validates a typed external-link graph against the document's schema version
// and linked spans.
func ValidateGraph(schemaVersion string, graph *Graph, used []LinkedSpan) error {
	if graph == nil && len(used) == 0 {
		return nil
	}
	if graph == nil || graph.SchemaVersion != Version || graph.Items == nil {
		return linkError("External link graph is missing or malformed")
	}
	if schemaVersion != "paper-0.2" {
		return linkError("Executed links require paper-0.2")
	}
	if err := validateCoverage(graph, used); err != nil {
		return err
	}
	for _, key := range sortedKeys(graph.Items) {
		item := graph.Items[key]
		if !nodeID.MatchString(key) || item.Native <= 0 {
			return linkError("Malformed external link identity")
		}
		if err := SafeHrefText(item.Href); err != nil {
			return err
		}
	}
	return validateSpans(graph, used)
}

func selectGraph(items map[string]LinkItem, uses []string) (*Graph, error) {
	selected := make(map[string]LinkItem, len(uses))
	for _, id := range uses {
		item, ok := items[id]
		if !ok {
			return nil, refusal("Undeclared retained external link")
		}
		selected[id] = item
	}
	return &Graph{SchemaVersion: Version, Items: selected}, nil
}

func validateCoverage(graph *Graph, used []LinkedSpan) error {
	ids := make(map[string]struct{}, len(used))
	for _, span := range used {
		if _, declared := graph.Items[span.LinkID]; !declared {
			return linkError("External link graph coverage differs")
		}
		ids[span.LinkID] = struct{}{}
	}
	if len(graph.Items) != len(ids) {
		return linkError("External link graph coverage differs")
	}
	return nil
}

func validateSpans(graph *Graph, used []LinkedSpan) error {
	for _, span := range used {
		if (span.SpanType != "text" && span.SpanType != "math" && span.SpanType != "image") || span.HasCitationLink {
			return linkError("Unsupported nested external/internal link")
		}
		if span.SpanType == "image" {
			item := graph.Items[span.LinkID]
			if !IsOrcidImage(span.SpanType, span.Source, item.Href, span.WidthSP, span.HeightSP) {
				return linkError("A linked image is not the ORCID logo")
			}
		}
	}
	return nil
}

// SafeHrefText validates href as a link a reader can follow, returning an error with the reason if not.
func SafeHrefText(href string) error {
	reason, err := links.SafeHref(href)
	if err != nil {
		return err
	}
	if reason != "" {
		return errors.New(reason)
	}
	return nil
}

// BlankText reports whether a link fragment lacks visible text. The page
// keeps such fragments as plain text to avoid an unnamed keyboard stop (decision 135).
func BlankText(text string) bool { return !figdesc.HasText(text) }

// MathTextOf extracts the text of a formula's MathML, printing √ before each msqrt's radicand.
func MathTextOf(mathml string) (string, error) {
	root, err := xmltree.Parse(mathml)
	if err != nil {
		return "", err
	}
	var builder strings.Builder
	mathTextOf(root, &builder)
	return builder.String(), nil
}

func mathTextOf(node *xmltree.Node, builder *strings.Builder) {
	if node.Name == "" {
		builder.WriteString(node.Text)
		return
	}
	if node.Name == "msqrt" {
		builder.WriteString("√")
	}
	for _, child := range node.Children {
		mathTextOf(child, builder)
	}
}
