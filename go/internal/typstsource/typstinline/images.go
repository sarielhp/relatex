package typstinline

import (
	"os"
	"path/filepath"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/mediamodel"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
)

// figuresDirectory is the export's directory of image files.
const figuresDirectory = "figs"

// imageFile is the path main.typ (or a chapter file, one directory down) reads the image span's file at.
func imageFile(ctx *core.Ctx, span *paperdoc.Span) string {
	return ctx.Assets.Prefix() + materializeImageFile(ctx, span)
}

func materializeImageFile(ctx *core.Ctx, span *paperdoc.Span) string {
	if span.Asset == nil {
		markup.LookupFail(`key not found: "asset"`)
	}
	assetID := *span.Asset
	keyBytes, err := canonjson.Marshal([]any{assetID, span.Placement})
	if err != nil {
		stagefail.Fail("%v", err)
	}
	key := string(keyBytes)
	if name, ok := ctx.Assets.Written(key); ok {
		return name
	}
	inv := ctx.Doc.Document.AssetsInventory()
	if inv == nil {
		markup.LookupFail(`key not found: "items"`)
	}
	if !inv.HasItems() {
		markup.LookupFail(`key not found: "items"`)
	}
	figure, ok := inv.Lookup(assetID)
	if !ok {
		markup.LookupFail("key not found: " + assetID)
	}
	rep := figure.RepresentationFor("typst", span.Placement)
	format, placement := "typst", span.Placement
	if pdf, ok := ownPDF(figure, rep, placement); ok {
		rep, format, placement = pdf, "original", nil
	}
	extension, known := mediamodel.Extensions[rep.MIMEType]
	if !known {
		stagefail.Fail("key not found: %s", strtext.TypstString(rep.MIMEType))
	}
	names := ctx.Assets.Names()
	if names == nil {
		names = ctx.Doc.Document.FigureStems(ctx.Doc.Root)
		ctx.Assets.SetNames(names)
	}
	if err := os.MkdirAll(filepath.Join(ctx.Doc.Directory, figuresDirectory), 0o755); err != nil {
		stagefail.Fail("%v", err)
	}
	source := ""
	if span.Source != nil {
		source = *span.Source
	}
	name := figuresDirectory + "/" + figure.Materialize(filepath.Join(ctx.Doc.Directory, figuresDirectory), format, placement,
		names.Claim(rep.SHA256, names.StemOf(assetID, source)+"."+extension))
	ctx.Assets.Record(key, name)
	return name
}
