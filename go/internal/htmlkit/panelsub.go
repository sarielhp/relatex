package htmlkit

import (
	"regexp"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
)

var subLabelPattern = regexp.MustCompile(`^(\([A-Za-z0-9]{1,3}\)|[A-Za-z0-9]{1,2}[.)])\s+(.+)$`)
var bareLabelPattern = regexp.MustCompile(`^\([A-Za-z0-9]{1,3}\)$`)

func panelSuffix(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return ""
	}
	if bareLabelPattern.MatchString(text) {
		return text
	}
	if match := subLabelPattern.FindStringSubmatch(text); match != nil {
		return match[1] + ": " + match[2]
	}
	return ": " + text
}

func panelCaptionText(id string, nodes map[string]*paperdoc.Node) (string, bool) {
	node := nodes[id]
	if node == nil {
		return "", false
	}
	var text strings.Builder
	hasMath := false
	for _, span := range node.Content {
		if span == nil {
			continue
		}
		if span.Type == "math" {
			hasMath = true
		}
		if span.Type == "text" && span.Text != nil {
			text.WriteString(*span.Text)
		}
	}
	for _, child := range node.Children {
		childText, childMath := panelCaptionText(child, nodes)
		text.WriteString(childText)
		if childMath {
			hasMath = true
		}
	}
	return text.String(), hasMath
}

func panelLabelOnly(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if match := subLabelPattern.FindStringSubmatch(text); match != nil {
		return match[1]
	}
	if bareLabelPattern.MatchString(text) {
		return text
	}
	return ""
}

func panelSubNames(float *paperdoc.Node, nodes map[string]*paperdoc.Node) map[string]string {
	if float == nil || float.Semantics == nil {
		return nil
	}
	var names map[string]string
	for _, p := range float.Semantics.Panels {
		text, hasMath := panelCaptionText(p.Caption, nodes)
		var suffix string
		if hasMath {
			suffix = panelLabelOnly(text)
		} else {
			suffix = panelSuffix(text)
		}
		if suffix == "" {
			continue
		}
		for _, id := range p.Images {
			if names == nil {
				names = make(map[string]string)
			}
			names[id] = suffix
		}
	}
	return names
}
