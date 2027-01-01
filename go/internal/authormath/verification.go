package authormath

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sarielhp/relatex/internal/authortex"
	"github.com/sarielhp/relatex/internal/command"
	"github.com/sarielhp/relatex/internal/omap"
	"github.com/sarielhp/relatex/internal/stagefail"
	"github.com/sarielhp/relatex/internal/texsandbox"
)

// preamble is MathVerification::PREAMBLE: standard packages, and math packages whose commands
// KaTeX and MathJax know too.
const preamble = "\\documentclass{article}\n\\usepackage{amsmath,amssymb,amsfonts,mathtools,bm,mathrsfs}\n"

type candidate struct {
	id     string
	nodes  []*MathNode
	source string
}

// verification is MathVerification: is the author's TeX self-contained? Every located
// formula is typeset again with a standard preamble and the kept macro block only, in one
// LuaLaTeX run through the same collector, and its MathML is compared with the paper's. A
// formula whose structure matches is verified; LuaTeX decides what the TeX means.
type verification struct {
	macros    map[string]Macro
	pkgList   []string
	nodes     []*MathNode
	root      string
	work      string
	doctor    *texsandbox.Doctor
	cache     bool
	packages  bool
	directory string
	prefix    string
}

func verify(nodes []*MathNode, macros map[string]Macro, packages []string, root, work, engine string) {
	v := &verification{
		macros:  macros,
		pkgList: packages,
		nodes:   nodes,
		root:    root,
		work:    work,
		doctor:  texsandbox.Current(engine),
		cache:   true,
	}
	candidates := v.candidates()
	if len(candidates) == 0 {
		return
	}
	v.pass(candidates, false)
	// Whether a math font package changes how letters map depends on the class too: formulas
	// that differ are tried again with the paper's font packages loaded.
	if len(v.pkgList) > 0 {
		differing := []candidate{}
		for _, item := range candidates {
			for _, node := range item.nodes {
				if node.TeX == nil || node.TeX.Status != "verified" {
					differing = append(differing, item)
					break
				}
			}
		}
		if len(differing) > 0 {
			v.pass(differing, true)
		}
	}
}

func (v *verification) candidates() []candidate {
	singles := [][]*MathNode{}
	grouped := omap.New[Reference, []*MathNode]()
	for _, node := range v.nodes {
		if node == nil {
			fail("expected a math node, got <nil>")
		}
		if node.TeX == nil || node.TeX.Status != "unverified" {
			continue
		}
		if node.TeX.Group.present() {
			node.TeX.Group.checkKey(grouped.Len() == 0)
			rows, _ := grouped.Get(node.TeX.Group)
			grouped.Set(node.TeX.Group, append(rows, node))
			continue
		}
		singles = append(singles, []*MathNode{node})
	}
	grouped.Each(func(_ Reference, rows []*MathNode) {
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].TeX.RowNum < rows[j].TeX.RowNum })
		singles = append(singles, rows)
	})
	result := make([]candidate, len(singles))
	for index, nodes := range singles {
		result[index] = candidate{id: CandidateID(index), nodes: nodes, source: candidateSource(nodes)}
	}
	return result
}

// collectorDigest is MathVerification.collector_digest: the collector's files (tex/*), by
// name and content, as Ruby joins them.
func collectorDigest(root string) string {
	paths, err := filepath.Glob(filepath.Join(root, "tex", "*"))
	if err != nil {
		fail("%v", err)
	}
	sort.Strings(paths)
	lines := []string{}
	for _, path := range paths {
		if strings.HasPrefix(filepath.Base(path), ".") {
			continue
		}
		lines = append(lines, filepath.Base(path)+"    # A candidate typeset before"+command.FileDigest(path))
	}
	return digest(strings.Join(lines, "\n"))
}

func digest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// cacheEpoch separates the outcomes kept since a run goes on behind every stop from older ones, which hold nothing for the formulas
// behind the sixth.
const cacheEpoch = "every-stop"

// cacheKey names what the typeset MathML of a candidate depends on: its source, the preamble with the macros, the collector and the TeX
// installation, whose update may set the same source differently.
func (v *verification) cacheKey(item candidate) string {
	if v.prefix == "" {
		v.prefix = digest(strings.Join([]string{cacheEpoch, v.preamble(), macroBlock(v.macros), collectorDigest(v.root), v.doctor.Fingerprint()},
			"\x00"))
	}
	return digest(v.prefix + "\x00" + item.source)
}

func cachePath(key string) string {
	return filepath.Join(command.CacheRoot(), "math-verification", key[:2], key+".json")
}

// cached: a candidate typeset before, with the same macros, preamble and collector, is not
// typeset again: its MathML is kept by content.
func (v *verification) cached(candidates []candidate) map[string][]string {
	if !v.cache {
		return v.typesetAll(candidates)
	}
	keys := map[string]string{}
	found := map[string][]string{}
	remaining := []candidate{}
	for _, item := range candidates {
		keys[item.id] = v.cacheKey(item)
		if value, ok := readCacheList(keys[item.id]); ok {
			found[item.id] = value
		} else {
			remaining = append(remaining, item)
		}
	}
	typeset := v.typesetAll(remaining)
	for id, mathml := range typeset {
		key, ok := keys[id]
		if !ok {
			stagefail.LookupFail(id)
		}
		writeCacheList(key, mathml)
		found[id] = mathml
	}
	return found
}

func candidateSource(nodes []*MathNode) string {
	tex := nodes[0].TeX
	if tex.Group.present() {
		rows := make([]string, len(nodes))
		for index, node := range nodes {
			rows[index] = authortex.Shipped(node.TeX.Text)
		}
		return "\\begin{" + tex.Environment + "}\n" + strings.Join(rows, "\\\\\n") + "\n\\end{" + tex.Environment + "}\\par\n"
	}
	text := authortex.Shipped(tex.Text)
	// Each candidate ends a paragraph: TeX stops after 100 errors within one.
	if tex.Form == "inline" {
		return "\\leavevmode\\setbox0\\hbox{$" + text + "$}\\par\n"
	}
	if tex.Environment != "" {
		return "\\begin{" + tex.Environment + "}\n" + text + "\n\\end{" + tex.Environment + "}\\par\n"
	}
	return "\\[\n" + text + "\n\\]\\par\n"
}

// preamble is the standard preamble, with the paper's math font packages on the second pass.
func (v *verification) preamble() string {
	text := preamble
	if v.packages {
		var textSb195 strings.Builder
		for _, name := range v.pkgList {
			textSb195.WriteString("\\usepackage" + name + "\n")
		}
		text += textSb195.String()
	}
	return text
}

func (v *verification) pass(candidates []candidate, packages bool) {
	v.packages, v.prefix = packages, ""
	v.directory = v.work
	if packages {
		v.directory = filepath.Join(v.work, "fonts")
	}
	mkdir(v.directory)
	for _, item := range candidates {
		writeFile(filepath.Join(v.directory, item.id+".tex"), item.source)
	}
	results := v.cached(candidates)
	for _, item := range candidates {
		judge(item, results[item.id])
	}
}

func mkdir(path string) {
	if err := os.MkdirAll(path, 0o755); err != nil {
		fail("%v", err)
	}
}

func writeFile(path, text string) {
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		fail("%v", err)
	}
}

func judge(item candidate, typeset []string) {
	// Nested formulas (\text{$x$}) come before their outer one: the last ones are the candidate's.
	if len(typeset) > len(item.nodes) {
		typeset = typeset[len(typeset)-len(item.nodes):]
	}
	for index, node := range item.nodes {
		diff := "not typeset"
		if index < len(typeset) && typeset[index] != "" {
			diff = Difference(node.MathML, typeset[index])
		}
		updated := *node.TeX
		if diff != "" {
			updated.Status = "unverified"
			updated.Reason = "math.source_differs"
			updated.Difference = diff
		} else {
			updated.Reason = ""
			updated.Difference = ""
			updated.Status = "verified"
		}
		node.TeX = &updated
	}
}

// typesetAll typesets the candidates after the standard preamble and the kept macro block.
func (v *verification) typesetAll(candidates []candidate) map[string][]string {
	if len(candidates) == 0 {
		return map[string][]string{}
	}
	ids := make([]string, len(candidates))
	for index, item := range candidates {
		ids[index] = item.id
	}
	typesetter := &Typesetter{
		Directory:    v.directory,
		Header:       v.preamble() + macroBlock(v.macros),
		Doctor:       v.doctor,
		ResourceRoot: v.root,
		Attempt:      "math-verification",
	}
	return typesetter.typeset(ids)
}

func macroBlock(macros map[string]Macro) string {
	definitions := make(map[string]authortex.Macro, len(macros))
	for name, macro := range macros {
		definitions[name] = authortex.Macro{Parameters: int(macro.Parameters), Body: macro.Body}
	}
	return authortex.BlockMacros(definitions) + PairedBlock(macros)
}
