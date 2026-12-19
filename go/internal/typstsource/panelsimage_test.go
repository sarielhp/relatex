package typstsource

import (
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/canonjson"
	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	"github.com/sarielhp/relatex/internal/typstsource/typstinline"
)

var panelsTestImageType = string([]byte{105, 109, 97, 103, 101})

func panelsTestImage(asset string, widthSP int64) *paperdoc.Span {
	return &paperdoc.Span{Type: panelsTestImageType, Asset: &asset, WidthSP: &widthSP}
}

// seededImages is an exporter whose image files are already written, so image()
// names them without an asset store (the materialisation is not under test).
func seededImages(spans ...*paperdoc.Span) *testWriter {
	e := &testWriter{}
	e.ctx = core.New(core.DocFacts{}, driver{})
	installUnits(e.ctx)
	for _, span := range spans {
		key, err := canonjson.Marshal([]any{*span.Asset, span.Placement})
		switch err {
		case nil:
			e.ctx.Assets.Record(string(key), *span.Asset)
		default:
			panic(err)
		}
	}
	return e
}

// An image wider than the text width (papers4/1035's width=\linewidth figures
// at 514.07pt) is set to its block's width; a narrower one keeps its width.
func TestWideImageFitsTheTextWidth(t *testing.T) {
	wide := panelsTestImage("wide", 33_700_000)
	e := seededImages(wide)
	if out := typstinline.Image(e.ctx, wide); !strings.Contains(out, "width: 100%") {
		t.Errorf("wide image not fitted:\n%s", out)
	}
	narrow := panelsTestImage("narrow", 3468276)
	e = seededImages(narrow)
	if out := typstinline.Image(e.ctx, narrow); !strings.Contains(out, "width: 52.72pt") {
		t.Errorf("narrow image resized:\n%s", out)
	}
	if got := e.ctx.ImageWidthPt(wide); got != pagesetup.TextWidthPt {
		t.Errorf("fitted width = %v, want the text width %vpt", got, pagesetup.TextWidthPt)
	}
}
