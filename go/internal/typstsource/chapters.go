package typstsource

import (
	"fmt"
	"strings"

	"github.com/sarielhp/relatex/internal/paperdoc"
	"github.com/sarielhp/relatex/internal/typstsource/bibliography"
	"github.com/sarielhp/relatex/internal/typstsource/core"
	"github.com/sarielhp/relatex/internal/typstsource/front"
	"github.com/sarielhp/relatex/internal/typstsource/markup"
	"github.com/sarielhp/relatex/internal/typstsource/pagesetup"
	"github.com/sarielhp/relatex/internal/typstsource/slides"
	strtext "github.com/sarielhp/relatex/internal/typstsource/text"
	"github.com/sarielhp/relatex/internal/typstsource/theorems"
	"github.com/sarielhp/relatex/internal/typstsource/typstheadings"
	"github.com/sarielhp/relatex/internal/typstsource/typstinline"
)

type bookFile struct {
	path    string
	content string
}

type unitSpec struct {
	front bool
	nodes []string
}

type renderedUnit struct {
	prefix  string
	body    string
	isFront bool
}

var ruleKeys = []string{"heading", "equation", "figure:image", "figure:table"}

func hasChapters(ctx *core.Ctx) bool {
	for id := range ctx.Doc.Nodes {
		node := ctx.Node(id)
		if node.Type == "section" && node.Semantics != nil && strtext.PtrText(node.Semantics.Counter) == "chapter" {
			return true
		}
	}
	return false
}

func renderBook(ctx *core.Ctx) (string, []bookFile) {
	ctx.Labels.BeginRender()
	ctx.Assets.Reset()
	var main string
	var files []bookFile
	for range 2 {
		ctx.Labels.BeginPass()
		main, files = renderBookPass(ctx)
	}
	return main, files
}

func renderBookPass(ctx *core.Ctx) (string, []bookFile) {
	ctx.BeginPass()
	ctx.Scope.BeginBook()
	ctx.Assets.SetPrefix("../")
	defer func() {
		ctx.Scope.EndBook()
		ctx.Assets.SetPrefix("")
	}()
	emitted := map[string]string{}
	units := bookUnits(ctx)
	rendered := make([]renderedUnit, 0, len(units)+1)
	for _, unit := range units {
		theorems.ResetUnitTheorems(ctx)
		prefix := mainRulePrefix(ctx, emitted)
		body := typstinline.ReleaseFloatNotes(markup.JoinPresent("\n\n", renderNodeSlice(ctx, core.Env{}, unit.nodes), closeAbstract(ctx)))
		if body == "" && !unit.front {
			continue
		}
		rendered = append(rendered, renderedUnit{prefix: prefix, body: body, isFront: unit.front})
	}
	settings := documentSettings(ctx)
	frontMatter := frontMatterBlock(ctx)
	if trailing := front.TrailingNotes(ctx, core.Env{}); trailing != "" {
		if len(rendered) > 0 {
			rendered[len(rendered)-1].body = markup.JoinPresent("\n\n", rendered[len(rendered)-1].body, trailing)
		} else {
			rendered = append(rendered, renderedUnit{body: trailing})
		}
	}
	return assembleBook(ctx, settings, frontMatter, rendered)
}

func assembleBook(ctx *core.Ctx, settings, frontMatter string, rendered []renderedUnit) (string, []bookFile) {
	if frontMatter != "" {
		if len(rendered) > 0 && rendered[0].isFront {
			rendered[0].body = markup.JoinPresent("\n\n", frontMatter, front.LicenceBlock(ctx), rendered[0].body)
		} else {
			rendered = append([]renderedUnit{{body: markup.JoinPresent("\n\n", frontMatter, front.LicenceBlock(ctx)), isFront: true}}, rendered...)
		}
	} else if licence := front.LicenceBlock(ctx); licence != "" && len(rendered) > 0 {
		rendered[0].body = markup.JoinPresent("\n\n", licence, rendered[0].body)
	}
	chapters := make([]renderedUnit, 0, len(rendered))
	for _, unit := range rendered {
		if unit.body != "" {
			chapters = append(chapters, unit)
		}
	}
	width := 2
	if len(chapters) >= 100 {
		width = 3
	}
	sections := joinNonEmpty(header, settings, bibliography.Setup(ctx))
	head := "#import \"../" + preambleFile + "\": *\n"
	if ctx.Bibliography.Styled() {
		head += "#import \"../" + markup.SupportDirectory + "/" + bibliography.BibliographyFile + "\": pergamon, ltd-bibliography\n"
	}
	files := make([]bookFile, 0, len(chapters))
	for index, unit := range chapters {
		relPath := fmt.Sprintf("chapters/%0*d.typ", width, index+1)
		include := "#include " + strtext.TypstString(relPath)
		if unit.prefix != "" {
			include = unit.prefix + "\n" + include
		}
		sections = append(sections, include)
		files = append(files, bookFile{
			path:    relPath,
			content: chapterImports(head, unit.body, typstheadings.ContentsRule(ctx)) + "\n" + unit.body + "\n",
		})
	}
	return strings.Join(sections, "\n\n") + "\n", files
}

// chapterImports adds to a chapter's imports the reset state main.typ defines: a state is global by its
// key, so the chapter's own definition is the same state its updates reach. contents is the function of the contents list's entries.
func chapterImports(head, body, contents string) string {
	if strings.Contains(body, resetStateName+".update(") || strings.Contains(body, resetStateName+".get()") {
		head += "#let " + resetStateName + " = state(\"" + resetStateName + "\", ())\n"
	}
	if strings.Contains(body, "ltd-aligned-tags(") || strings.Contains(body, "ltd-spread(") {
		head += tagBelowState + "\n" + alignedTagsHelper + "\n" + spreadHelper + "\n"
	}
	if strings.Contains(body, "#ltd-mark(") {
		head += pagesetup.MarkDefinition + "\n"
	}
	if strings.Contains(body, "#ltd-toc(") {
		head += contents + "\n"
	}
	if strings.Contains(body, "ltd-slide-fit(") {
		head += slides.SlideFitHelper + "\n"
	}
	return head
}

func joinNonEmpty(items ...string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		if item != "" {
			out = append(out, item)
		}
	}
	return out
}

func bookUnits(ctx *core.Ctx) []unitSpec {
	kids := ctx.Node(ctx.Doc.Document.Root).Children
	units := []unitSpec{}
	pending := []string{}
	sawSection := false
	for _, id := range kids {
		node := ctx.Node(id)
		if node.Type != "section" {
			pending = append(pending, id)
			continue
		}
		if !sawSection {
			sawSection = true
			units = append(units, unitSpec{front: true, nodes: pending})
			pending = nil
		} else if len(pending) > 0 {
			units = append(units, unitSpec{nodes: pending})
			pending = nil
		}
		if isPartSection(ctx, node) {
			units = append(units, partUnits(ctx, node)...)
		} else {
			units = append(units, unitSpec{nodes: []string{id}})
		}
	}
	if !sawSection {
		units = append(units, unitSpec{front: true, nodes: pending})
	} else if len(pending) > 0 {
		units = append(units, unitSpec{nodes: pending})
	}
	return units
}

func isPartSection(ctx *core.Ctx, node *paperdoc.Node) bool {
	if node.Semantics != nil && strtext.PtrText(node.Semantics.Counter) == "part" {
		return true
	}
	for _, cid := range node.Children {
		child := ctx.Node(cid)
		if child.Type == "section" && child.Semantics != nil && strtext.PtrText(child.Semantics.Counter) == "chapter" {
			return true
		}
	}
	return false
}

func partUnits(ctx *core.Ctx, section *paperdoc.Node) []unitSpec {
	units := []unitSpec{}
	pending := []string{}
	for _, cid := range section.Children {
		if ctx.Node(cid).Type != "section" {
			pending = append(pending, cid)
			continue
		}
		if len(pending) > 0 {
			units = append(units, unitSpec{nodes: pending})
			pending = nil
		}
		units = append(units, unitSpec{nodes: []string{cid}})
	}
	if len(pending) > 0 {
		units = append(units, unitSpec{nodes: pending})
	}
	return units
}

func mainRulePrefix(ctx *core.Ctx, emitted map[string]string) string {
	lines := []string{}
	for _, key := range ruleKeys {
		active := ctx.Scope.ActiveRule(key)
		if active != "" && emitted[key] != active {
			lines = append(lines, active)
			emitted[key] = active
		}
	}
	return strings.Join(lines, "\n")
}
