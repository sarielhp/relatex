package engine

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/command"
)

// A profile of 176 bytes with one text tag (offset 156, 16 bytes: "ab", its terminator and
// leftover memory) and one curve tag whose zero-free bytes stay.
func TestClearProfilePadding(t *testing.T) {
	header := make([]byte, 132)
	binary.BigEndian.PutUint32(header, 176)
	copy(header[36:], "acsp")
	binary.BigEndian.PutUint32(header[128:], 2)
	tags := []byte{}
	for _, entry := range []struct {
		signature      string
		offset, length uint32
	}{{"cprt", 156, 16}, {"rTRC", 172, 4}} {
		tags = append(tags, entry.signature...)
		tags = binary.BigEndian.AppendUint32(tags, entry.offset)
		tags = binary.BigEndian.AppendUint32(tags, entry.length)
	}
	prefix := append([]byte("1 0 obj\nstream\n"), append(header, tags...)...)
	written := append(bytes.Clone(prefix), "text\x00\x00\x00\x00ab\x00XYZW\x00XYZW\nendstream\n"...)
	path := filepath.Join(t.TempDir(), "expanded.pdf")
	if err := os.WriteFile(path, written, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := clearProfilePadding(path); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := append(bytes.Clone(prefix), "text\x00\x00\x00\x00ab\x00\x00\x00\x00\x00\x00XYZW\nendstream\n"...)
	if !bytes.Equal(got, want) {
		t.Errorf("clearProfilePadding:\n got %q\nwant %q", got, want)
	}
}

// xfig's X.pstex is EPS under another name: it converts like an .eps, to X-pstex-converted-to.pdf, and
// the plain X.pdf the graphics rule of pstexRule reads is made beside it. Its text file X.pstex_t is no figure.
func TestPstexFiguresConvertLikeEPS(t *testing.T) {
	source := t.TempDir()
	if err := os.WriteFile(filepath.Join(source, "main.tex"), []byte(`\includegraphics{one.ps}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"dudv.pstex", "dudv.pstex_t", "plot.eps", "one.ps", "two.ps", "two.pdf"} {
		if err := os.WriteFile(filepath.Join(source, name), []byte("%!PS-Adobe-3.0 EPSF-3.0\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(tool string, arguments []string, _ string) Stage {
		switch tool {
		case "epstopdf":
			_ = os.WriteFile(strings.TrimPrefix(arguments[0], "--outfile="), []byte("%PDF-1.5"), 0o644)
		case "qpdf":
			_ = os.WriteFile(arguments[len(arguments)-1], []byte("%PDF-1.5 normalized"), 0o644)
		}
		return Stage{Receipt: command.Receipt{Exit: 0, HasExit: true}}
	}
	prepareEPSAssets(source, run)
	for _, want := range []string{"dudv-pstex-converted-to.pdf", "dudv.pdf", "plot-eps-converted-to.pdf", "plot.pdf", "one-ps-converted-to.pdf", "one.pdf"} {
		if !isFile(filepath.Join(source, want)) {
			t.Errorf("%s was not made", want)
		}
	}
	if isFile(filepath.Join(source, "two-ps-converted-to.pdf")) {
		t.Error("a .ps no source names was converted")
	}
	if isFile(filepath.Join(source, "dudv.pstex_t-pstex-converted-to.pdf")) {
		t.Error("the .pstex_t text file was converted")
	}
	if got := epsPDFName("a/b.PSTEX"); got != "a/b-pstex-converted-to.pdf" {
		t.Errorf("epsPDFName = %q", got)
	}
}

// Both builds carry the .pstex graphics rule, the control build too: without it stock LuaLaTeX stops with
// "Unknown graphics extension: .pstex" before the paper is read (enet, a paper made for dvips).
func TestEveryBuildDeclaresThePstexGraphicsRule(t *testing.T) {
	p := &Probe{main: "paper.tex"}
	for _, strategy := range []string{"control", "external"} {
		got := p.wrapper(strategy)
		if !strings.Contains(got, `\epstopdfDeclareGraphicsRule{.pstex}{pdf}{.pdf}{\ETE@epstopdf{#1}}`) || !strings.HasSuffix(got, "\\input{paper.tex}\n") {
			t.Errorf("%s wrapper = %q", strategy, got)
		}
		// epstopdf-base loaded with no graphics package defines no rule command (1812.09233).
		if !strings.Contains(got, `\ifdefined\epstopdfDeclareGraphicsRule`) {
			t.Errorf("%s wrapper declares the rule unguarded: %q", strategy, got)
		}
	}
}

func TestMissingEPSNamesTheAuthorsInput(t *testing.T) {
	dir := t.TempDir()
	long := strings.Repeat("figures/", 9) + "zone"
	for _, tc := range []struct{ name, input, output, missing, kind, want string }{
		{"missing EPS", "zone.eps", "zone-eps-converted-to.pdf", "zone-eps-converted-to.pdf", "not found:", "Missing EPS file `zone.eps'."},
		{"custom suffix and directory", "zone.eps", "out/zone-converted.pdf", "out/zone-converted.pdf", "not found:", "Missing EPS file `zone.eps'."},
		{"nested path with spaces", "figs/panel A.eps", "figs/panel A-eps-converted-to.pdf", "figs/panel A-eps-converted-to.pdf", "not found:", "Missing EPS file `figs/panel A.eps'."},
		{"wrapped warning and error", long + ".eps", long + "-eps-converted-to.pdf", long + "-eps-converted-to.pdf", "not found:", "Missing EPS file `" + long + ".eps'."},
		{"explicit PDF", "zone-eps-converted-to.pdf", "", "zone-eps-converted-to.pdf", "not found:", ""},
		{"input present, conversion failed", "", "zone-eps-converted-to.pdf", "zone-eps-converted-to.pdf", "not found:", ""},
		{"other missing EPS", "a/zone.eps", "a/zone-eps-converted-to.pdf", "b/zone-eps-converted-to.pdf", "not found:", ""},
		{"existing damaged PDF", "zone.eps", "zone-eps-converted-to.pdf", "zone-eps-converted-to.pdf", "is unreadable", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wrap := func(line string) string {
				for index := logWidth; index < len(line); index += logWidth + 1 {
					line = line[:index] + "\n" + line[index:]
				}
				return line + "\n"
			}
			log := ""
			if tc.input != "" {
				log = wrap("LaTeX Warning: File `"+tc.input+"' not found on input line 4.") + "\n"
			}
			driver := wrap("! Package luatex.def Error: File `" + tc.missing + "' " + tc.kind + " using draft setting.")
			sourceLine := `\includegraphics{` + tc.input + "}"
			contextLine := sourceLine
			if tc.input == long+".eps" {
				contextLine = "...s/figures/figures/figures/figures/zone.eps}"
				if err := os.WriteFile(filepath.Join(dir, "paper.tex"), []byte("\n\n\n"+sourceLine+"\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			context := "l.4 " + contextLine + "\n"
			terminal := log + driver + context
			transcript := log + wrap("Package epstopdf Info: Source file: <"+tc.input+">") +
				wrap("(epstopdf)             Output file: <"+tc.output+">") +
				wrap("(epstopdf)             Command: <repstopdf --outfile="+tc.output+" "+tc.input+">") +
				"(epstopdf)             \\includegraphics on input line 4.\nPackage epstopdf Info: Output file is already uptodate.\n\n" + driver + context
			path := filepath.Join(dir, "paper.log")
			if err := os.WriteFile(path, []byte(transcript), 0o600); err != nil {
				t.Fatal(err)
			}
			got := describeTeXFailure(buildLogErrors(terminal, path, dir), dir)
			message := tc.want
			if message == "" {
				first, _, _ := strings.Cut(driver, "\n")
				message = stripText(strings.TrimPrefix(first, "!"))
			}
			if got != "LuaLaTeX failed on the paper: "+message+"\n  at line 4: "+contextLine {
				t.Errorf("unexpected diagnostic: %s", got)
			}
		})
	}
}

func TestDraftEPSWarningDoesNotRenameLaterDirectPDFRead(t *testing.T) {
	const driver = "! Package luatex.def Error: File `zone-eps-converted-to.pdf' not found:"
	const invocation = "LaTeX Warning: File `zone.eps' not found on input line 4.\n\n" +
		"Package epstopdf Info: Source file: <zone.eps>\n(epstopdf)  Output file: <zone-eps-converted-to.pdf>\n" +
		"(epstopdf)  Command: <repstopdf zone.eps>\n(epstopdf)  \\includegraphics on input line 4.\n\n"
	for _, context := range []string{`l.5 \Gread@pdftex{zone-eps-converted-to.pdf}`, `l.4 \includegraphics[draft]{zone.eps}\Gread@pdftex{zone-eps-converted-to.pdf}`} {
		log := invocation + driver + "\n" + context + "\n"
		if name := missingEPSInput(lines(log), len(lines(invocation)), t.TempDir()); name != "" {
			t.Errorf("%s misattributed to %q", context, name)
		}
	}
}

func TestMissingEPSRequiresTheFailingGraphicsCall(t *testing.T) {
	const src = "figures/figures/figures/figures/figures/zone.eps"
	const invocation = "LaTeX Warning: File `" + src + "' not found on input line 4.\n\n" +
		"Package epstopdf Info: Source file: <" + src + ">\n(epstopdf)  Output file: <out/custom.pdf>\n" +
		"(epstopdf)  Command: <repstopdf>\n(epstopdf)  \\includegraphics on input line 4.\n\n"
	const driver = "! Package luatex.def Error: File `out/custom.pdf' not found:\n"
	for _, tc := range []struct{ name, context, want string }{
		{"direct macro after draft inclusion", "l.4 ...figures/figures/figures/zone.eps}", ""},
		{"macro filename with custom output", `l.4 ...\includegraphics{\epsname }`, src},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			row := `\includegraphics[draft]{` + src + `}\directread{` + src + "}"
			if err := os.WriteFile(filepath.Join(dir, "paper.tex"), []byte("\n\n\n"+row+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			log := lines(invocation + driver + tc.context + "\n")
			if got := missingEPSInput(log, len(lines(invocation)), dir); got != tc.want {
				t.Errorf("source = %q, want %q", got, tc.want)
			}
		})
	}
}
