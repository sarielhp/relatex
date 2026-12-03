package figures

import "strings"

// Directory is PaperImages::DIRECTORY: the folder beside the page that holds the
// figures (the EPUB 3 layout, decision 058).
const Directory = "figs"

// Original is one figure's original: the source PDF or the cropped JPEG it was made from.
type Original struct {
	Asset     string // the asset id in document.json
	Digest    string // the original's SHA-256
	Extension string // its file extension
}

// SpanPlan is one displayed image occurrence's naming and identity inputs for PlanTyped.
type SpanPlan struct {
	Asset     string
	Source    string
	Digest    string
	Extension string
}

// PlanTyped computes the file paths for displayed images and originals from typed inputs.
func PlanTyped(spans []SpanPlan, originals []Original) (displayed, originalsMap map[string]string) {
	refs := make([]SpanRef, len(spans))
	for i, s := range spans {
		refs[i] = SpanRef{Asset: s.Asset, Source: s.Source}
	}
	names := StemsOf(refs)
	displayed, originalsMap = map[string]string{}, map[string]string{}
	for _, span := range spans {
		if _, named := displayed[span.Digest]; named {
			continue
		}
		stem := names.StemOf(span.Asset, span.Source)
		displayed[span.Digest] = Directory + "/" + names.Claim(span.Digest, stem+"."+span.Extension)
	}
	for _, source := range originals {
		if _, named := originalsMap[source.Digest]; named {
			continue
		}
		stem := names.StemOf(source.Asset, "")
		originalsMap[source.Digest] = Directory + "/" + names.Claim(source.Digest, stem+"."+source.Extension,
			stem+"-source."+source.Extension)
	}
	return displayed, originalsMap
}

// CaseTwinsTyped returns author figure files whose stems differ only in case.
func CaseTwinsTyped(spans []SpanRef) []Twin {
	type holder struct{ stem, origin, asset string }
	held := map[string]holder{}
	reported := map[[2]string]bool{}
	twins := []Twin{}
	for _, span := range spans {
		stem, named := SourceStemOf(span.Source)
		if !named {
			continue
		}
		first, found := held[strings.ToLower(stem)]
		if !found {
			held[strings.ToLower(stem)] = holder{stem, span.Source, span.Asset}
			continue
		}
		pair := [2]string{first.origin, span.Source}
		if first.stem != stem && !reported[pair] {
			reported[pair] = true
			twins = append(twins, Twin{
				First: first.origin, Second: span.Source,
				FirstAsset: first.asset, SecondAsset: span.Asset,
				Identical: first.asset == span.Asset,
			})
		}
	}
	return twins
}
