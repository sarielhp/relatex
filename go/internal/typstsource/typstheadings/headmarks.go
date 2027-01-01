package typstheadings

import (
	"slices"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// headMark is the line of the mark a heading sets for the page heads (pagesetup.HeadNames), none when they name none by it.
// title is the heading's own title as Typst, printed where it holds a formula or a reference.
func headMark(ctx *core.Ctx, node *paperdoc.Node, title func(cut bool) string) []string {
	mark, ok := ctx.Page.Heads.Take(node.ID)
	if !ok {
		return nil
	}
	args := []string{}
	if mark.Opens {
		args = append(args, "opens: true")
	}
	for _, side := range mark.Sides {
		args = append(args, side.Side+": "+headName(side.Name, title))
	}
	return []string{"#ltd-mark(" + strings.Join(args, ", ") + ")"}
}

// headName is a name as the argument of #ltd-mark.
func headName(name *pagesetup.HeadName, title func(cut bool) string) string {
	switch {
	case name == nil:
		return "none"
	case name.Plain:
		return "[" + strtext.ProtectStart(strtext.Escape(name.Text())) + "]"
	case title(name.Cut) == "":
		return "none"
	case name.Upper:
		return "[" + strtext.ProtectStart(strtext.Escape(name.Before)) + "#upper[" + title(name.Cut) + "]]"
	}
	return "[" + strtext.ProtectStart(strtext.Escape(name.Before)+title(name.Cut)) + "]"
}

// headTitle is the heading's title as Typst; of a title printed under a line of its own ("Chapter 7"), what stands
// under that line, "" when the two are not on lines of their own.
func headTitle(ctx *core.Ctx, env core.Env, node *paperdoc.Node, info *headingInfo, cut bool) string {
	if !cut {
		return headingTitle(ctx, env, node, info)
	}
	for index, span := range slices.Backward(node.Content) {
		if span.LineBreak {
			under := *node
			under.Content = node.Content[index+1:]
			return headingTitle(ctx, env, &under, &headingInfo{titleEnd: strtext.Size(markup.Marked(&under))})
		}
	}
	return ""
}
