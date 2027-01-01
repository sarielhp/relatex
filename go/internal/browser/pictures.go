package browser

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sarielhp/relatex/internal/figures"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// inlineAttributes are the attributes the page gives a figure shown as inline SVG (decision 146),
// beside those of its file's root but its size.
var inlineAttributes = []string{"aria-label", "data-asset", "data-height-sp", "data-kind", "data-src", "data-width-sp", "id", "role", "style"}

var urlReference = regexp.MustCompile(`url\(\s*(['"]?)#`)

// pictureMarkup is a figure file as the page must hold it inline (decision 146): its root's
// attributes but width and height, and its content as the inventory reads it back (each element's
// name, attributes and children, blank text left out), every id prefixed and every local
// reference with it; and the ids it holds.
type pictureMarkup struct {
	root    map[string]string
	content []any
	ids     []string
}

// readPictureMarkup reads an SVG file into its inline markup with ids prefixed by prefix.
func readPictureMarkup(data []byte, prefix string) (pictureMarkup, error) {
	decoder := xml.NewDecoder(bytes.NewReader(xmltree.AttributeWhitespace(xmltree.Characters(data))))
	reader := &pictureReader{prefix: prefix}
	for {
		token, err := decoder.RawToken()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return pictureMarkup{}, err
		}
		if err := reader.token(token); err != nil {
			return pictureMarkup{}, err
		}
	}
	if len(reader.stack) == 0 && reader.top != nil {
		reader.result.content = pictureChildren(reader.top.Children)
		return reader.result, nil
	}
	return pictureMarkup{}, errors.New("no SVG root")
}

// pictureReader is the state of one SVG file's walk: its markup so far, the open elements, and the
// root element.
type pictureReader struct {
	prefix string
	result pictureMarkup
	stack  []*xmltree.Node
	top    *xmltree.Node
}

func (r *pictureReader) token(token xml.Token) error {
	switch typed := token.(type) {
	case xml.StartElement:
		return r.start(typed)
	case xml.EndElement:
		if len(r.stack) == 0 {
			return errors.New("unbalanced end tag")
		}
		r.stack = r.stack[:len(r.stack)-1]
	case xml.CharData:
		if len(r.stack) > 0 {
			appendText(r.stack[len(r.stack)-1], string(typed))
		}
	}
	return nil
}

// start opens an element: the root keeps its attributes but its size, every other element takes the
// prefixed values of its id and local references.
func (r *pictureReader) start(start xml.StartElement) error {
	if len(r.stack) == 0 && r.top != nil {
		return errors.New("more than one root")
	}
	element := &xmltree.Node{Name: start.Name.Local, Attrs: map[string]string{}}
	for _, attribute := range start.Attr {
		name, value := spelled(attribute.Name), attribute.Value
		if len(r.stack) == 0 {
			if name != "width" && name != "height" {
				element.Attrs[name] = value
			}
			continue
		}
		value = withPrefix(start.Name.Local, name, value, r.prefix)
		if name == "id" {
			r.result.ids = append(r.result.ids, value)
		}
		element.Attrs[name] = value
	}
	if len(r.stack) == 0 {
		r.result.root = element.Attrs
		r.top = element
	} else {
		parent := r.stack[len(r.stack)-1]
		parent.Children = append(parent.Children, element)
	}
	r.stack = append(r.stack, element)
	return nil
}

// appendText adds text to an element, joined to the text before it as a page's parser joins it.
func appendText(element *xmltree.Node, text string) {
	if n := len(element.Children); n > 0 && element.Children[n-1].Name == "" {
		element.Children[n-1].Text += text
		return
	}
	element.Children = append(element.Children, &xmltree.Node{Text: text})
}

// pictureChildren projects the SVG tree into the browser inventory's element and text records.
func pictureChildren(children []*xmltree.Node) []any {
	kept := []any{}
	for _, child := range children {
		if child.Name != "" {
			kept = append(kept, toCanon(pictureChildNode{Tag: child.Name, Attributes: child.Attrs, Children: pictureChildren(child.Children)}))
		} else if strings.TrimSpace(child.Text) != "" {
			kept = append(kept, child.Text)
		}
	}
	return kept
}

func spelled(name xml.Name) string {
	if name.Space == "" {
		return name.Local
	}
	return name.Space + ":" + name.Local
}

// withPrefix is an attribute's value with the figure's ids prefixed: an id, a local href, url(#…).
// An <a> element's href names the page (a citation inside the drawing), not a figure id.
func withPrefix(element, name, value, prefix string) string {
	switch {
	case name == "id":
		return prefix + value
	case element != "a" && (name == "href" || strings.HasSuffix(name, ":href")) && strings.HasPrefix(value, "#"):
		return "#" + prefix + value[1:]
	}
	return urlReference.ReplaceAllString(value, "url(${1}#"+prefix)
}

// shownContent is the markup as the page shows it: as it is when it holds a link, else in one group that screen readers pass over, since the
// figure is one picture with a name (Orca says no picture that shows it words).
func shownContent(content []any) []any {
	if holdsLink(content) {
		return content
	}
	return []any{toCanon(pictureChildNode{Tag: "g", Attributes: map[string]string{"aria-hidden": "true"}, Children: content})}
}

func holdsLink(content []any) bool {
	return slices.ContainsFunc(content, func(child any) bool {
		node, element := child.(map[string]any)
		return element && (node["tag"] == "a" || holdsLink(asList(node["children"])))
	})
}

// validateInlinePicture checks a figure shown as inline SVG (decision 146) against the bytes the
// document displays for it: the file's root attributes and its whole markup, ids prefixed by the
// figure's id, at the file's intrinsic size. It returns the ids the markup holds.
func validateInlinePicture(image imageObservation, span imageSpan, document paperView) pictureMarkup {
	data, _ := figures.Displayed(document.record, span.record)
	markup, err := readPictureMarkup(data, toS(span.id.raw)+"-")
	if err != nil {
		fail("Inline figure file is not SVG: %v", err)
	}
	root := asMap(image.root.required())
	for name, value := range markup.root {
		if !equalValues(root[name], value) {
			fail("Browser changed inline figure root %s", name)
		}
	}
	expectEqual(image.content.required(), shownContent(markup.content), "Browser changed inline figure markup")
	box := strings.Fields(strings.ReplaceAll(toS(markup.root["viewBox"]), ",", " "))
	rejectIf(len(box) != 4, "Inline figure has no viewBox")
	for index, dimension := range []field{span.width, span.height} {
		points, parseErr := strconv.ParseFloat(box[2+index], 64)
		rejectIf(parseErr != nil || !(points > 0) || math.Abs(points*96/72-pixels(dimension.required())) >= 1.0, "Browser changed SVG intrinsic dimensions")
	}
	return markup
}
