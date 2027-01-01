package blocks

import (
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/typstmath"
)

// writtenTags are the tags of a display's rows as its lines hold them: a string, or a box of text where the tag holds a formula of its
// own or a link; "" for a row without a tag.
func writtenTags(ctx *core.Ctx, env core.Env, display *paperdoc.Node, index int, tags []string) []string {
	forms, spans := []string{}, display.Content
	if index >= 0 && index < len(spans) {
		if math := ctx.Node(markup.ReqStr(spans[index].Node, "node")); math != nil {
			forms = ctx.LabelForms(math.ID, markup.ReqStr(math.MathML, "mathml"))
		}
	}
	if len(tags) == 1 && tags[0] != "" && index >= 0 && index < len(spans) && (len(forms) == 0 || forms[0] == "") {
		forms = []string{tagMarkup(ctx, env, display, index, tags[0])}
	}
	written := make([]string, len(tags))
	for i, tag := range tags {
		switch {
		case tag == "":
		case i < len(forms) && forms[i] != "":
			written[i] = "#box[" + forms[i] + "]"
		default:
			written[i] = typstmath.Quote(tag)
		}
	}
	return written
}
