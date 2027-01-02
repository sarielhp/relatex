package typstfloats

import (
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// outerBulletSkip is the characters of list's first item that print the enclosing item's bullet. An \item with no text of its
// own before a nested list has its bullet set on the nested list's first line, so the document holds it ahead of that item's
// own marker ("• – if"). The enclosing list prints it, so the item's text must not. Two markers in a row are required,
// and a nested item whose own label is recorded has no other ahead of it: the second marker is then the author's ("– - 5 degrees").
func outerBulletSkip(ctx *core.Ctx, list, first *paperdoc.Node) int {
	id, ok := ctx.Parents.ID(list.ID)
	if !ok {
		return 0
	}
	item := ctx.Doc.Nodes[id]
	if item.Type != "list_item" || len(item.Children) == 0 || item.Children[0] != list.ID {
		return 0
	}
	if outer, ok := ctx.Parents.ID(item.ID); !ok || ctx.Doc.Nodes[outer].Type != "unordered_list" {
		return 0
	}
	if inner, ok := ctx.Parents.ID(first.ID); ok && ctx.Doc.Nodes[inner].ItemLabel != nil {
		return 0
	}
	text := markup.Marked(first)
	own := markup.Bullet.FindString(text)
	if own == "" || !markup.Bullet.MatchString(text[len(own):]) {
		return 0
	}
	return strtext.RuneOffset(text, len(own))
}
