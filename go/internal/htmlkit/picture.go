package htmlkit

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/figures"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/xmltree"
)

// PictureSource is the prefix of the source a picture TeX drew carries: its crop of the PDF
// (decision 137).
const PictureSource = "rendered/"

const svgNamespace = "http://www.w3.org/2000/svg"

// Picture is a figure the page shows as inline SVG (decision 146): the root attributes of its file
// but its size (the page sizes it as it sizes an image), and the file's content with every id
// prefixed by the figure's own.
type Picture struct {
	Attributes []xml.Attr
	Content    string
}

// PictureForbidden are the SVG elements a figure shown inline may not hold: a style sheet would
// apply to the whole page (and name ids the prefix renames), script and foreign content run or
// hold markup the page does not check.
var PictureForbidden = map[string]bool{"style": true, "script": true, "foreignObject": true}

var pictureReference = regexp.MustCompile(`url\(\s*(['"]?)#`)

// InlinePictureSpan is the inline form of an image span (decision 146): a picture TeX drew (its source
// a crop, decision 137) that is neither decorative nor a link, whose displayed form is an SVG holding
// text (its labels passed decision 137's check) and no forbidden element. Any other image is an img.
func InlinePictureSpan(doc *paperdoc.Document, span *paperdoc.Span) (Picture, bool) {
	if doc == nil || span == nil || span.Source == nil || !strings.HasPrefix(*span.Source, PictureSource) ||
		(span.Decorative != nil && *span.Decorative) || span.ExternalLink != nil {
		return Picture{}, false
	}
	data, mime := figures.Displayed(map[string]any{"assets": doc.Assets}, span.Map())
	if mime != "image/svg+xml" {
		return Picture{}, false
	}
	id := ""
	if span.ID != nil {
		id = *span.ID
	}
	picture, err := inlineSVG(data, id+"-")
	if err != nil {
		return Picture{}, false
	}
	return picture, true
}

// inlineSVG rewrites an SVG file as the content of an inline svg element whose ids carry prefix;
// an error when it is not an SVG with text and without forbidden elements.
func inlineSVG(data []byte, prefix string) (Picture, error) {
	decoder := xml.NewDecoder(bytes.NewReader(xmltree.AttributeWhitespace(xmltree.Characters(data))))
	writer := &svgWriter{prefix: prefix}
	for {
		token, err := decoder.RawToken()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Picture{}, err
		}
		if err := writer.token(token); err != nil {
			return Picture{}, err
		}
	}
	if !writer.text {
		return Picture{}, errors.New("no text")
	}
	writer.picture.Content = writer.content.String()
	return writer.picture, nil
}

// svgWriter is the state of one SVG file's rewrite: its markup so far, the depth, whether it holds text, and whether
// its last start tag waits for content.
type svgWriter struct {
	content strings.Builder
	picture Picture
	prefix  string
	depth   int
	text    bool
	open    bool
}

func (w *svgWriter) token(token xml.Token) error {
	switch typed := token.(type) {
	case xml.StartElement:
		return w.start(typed)
	case xml.EndElement:
		w.end(typed)
	case xml.CharData:
		w.characters(typed)
	}
	return nil
}

func (w *svgWriter) start(start xml.StartElement) error {
	name := qualified(start.Name)
	if w.depth == 0 {
		w.picture.Attributes = rootAttributes(start.Attr)
		if name != "svg" || !slices.Contains(w.picture.Attributes, xml.Attr{Name: xml.Name{Local: "xmlns"}, Value: svgNamespace}) {
			return errors.New("not an SVG")
		}
		w.depth++
		return nil
	}
	if PictureForbidden[name] {
		return errors.New("forbidden element " + name)
	}
	w.text = w.text || name == "text"
	closeTag(&w.content, &w.open)
	w.content.WriteString("<" + name)
	for _, attribute := range start.Attr {
		w.content.WriteString(" " + qualified(attribute.Name) + `="` + attributeEscaper.Replace(prefixed(name, attribute, w.prefix)) + `"`)
	}
	w.open = true
	w.depth++
	return nil
}

func (w *svgWriter) end(end xml.EndElement) {
	w.depth--
	if w.depth == 0 {
		return
	}
	if w.open {
		w.content.WriteString("/>")
		w.open = false
		return
	}
	w.content.WriteString("</" + qualified(end.Name) + ">")
}

func (w *svgWriter) characters(data xml.CharData) {
	if w.depth > 0 {
		closeTag(&w.content, &w.open)
		w.content.WriteString(textEscaper.Replace(string(data)))
	}
}

var textEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// attributeEscaper writes an attribute value so the HTML and the XHTML parser read it alike: white
// space a character reference put in the file's value (literal white space is a space by then,
// xmltree.AttributeWhitespace) is a character reference again, which an XML parser does not normalize.
var attributeEscaper = strings.NewReplacer("'", "&#39;", "&", "&amp;", `"`, "&quot;", "<", "&lt;", ">", "&gt;",
	"\t", "&#9;", "\n", "&#10;", "\r", "&#13;")

func closeTag(content *strings.Builder, open *bool) {
	if *open {
		content.WriteString(">")
		*open = false
	}
}

// rootAttributes are the file's root attributes but its width and height.
func rootAttributes(attributes []xml.Attr) []xml.Attr {
	kept := []xml.Attr{}
	for _, attribute := range attributes {
		if attribute.Name.Space == "" && (attribute.Name.Local == "width" || attribute.Name.Local == "height") {
			continue
		}
		kept = append(kept, attribute)
	}
	return kept
}

// prefixed is an attribute's value with the figure's ids prefixed: an id, a local href, a url(#…)
// reference. An <a> element's href names the page (a citation inside the drawing links to its
// bibliography entry), not an id of the figure's own, so it is not prefixed.
func prefixed(element string, attribute xml.Attr, prefix string) string {
	switch {
	case attribute.Name.Space == "" && attribute.Name.Local == "id":
		return prefix + attribute.Value
	case element != "a" && attribute.Name.Local == "href" && strings.HasPrefix(attribute.Value, "#"):
		return "#" + prefix + attribute.Value[1:]
	}
	return pictureReference.ReplaceAllString(attribute.Value, "url(${1}#"+prefix)
}

// qualified is a name as the file spells it, its prefix kept.
func qualified(name xml.Name) string {
	if name.Space == "" {
		return name.Local
	}
	return name.Space + ":" + name.Local
}

// PictureAttributes is the root attributes written as HTML attributes.
func (p Picture) PictureAttributes() string {
	var builder strings.Builder
	for _, attribute := range p.Attributes {
		builder.WriteString(" " + qualified(attribute.Name) + `="` + attributeEscaper.Replace(attribute.Value) + `"`)
	}
	return builder.String()
}
