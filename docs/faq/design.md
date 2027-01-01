# reLaTeX design FAQ

Why reLaTeX works the way it does: the choices an outsider asks about, each with its reason. For what the
program does and how to run it, see the [FAQ](index.md) and the [user guide](../guide/index.md).

- D1 [How was reLaTeX built?](#how-built)
- D2 [Why run LuaLaTeX instead of emulating TeX?](#engine-lualatex)
- D3 [Why verify against the PDF?](#verify-against-pdf)
- D4 [Why are the checks independent of the converter?](#independent-checks)
- D5 [Why diagnostics instead of stopping?](#diagnostics)
- D6 [Is it safe to convert someone else's LaTeX?](#trusted-sources)
- D7 [Why is EPUB 3 the target?](#epub3)
- D8 [What is in an export, and why?](#export-directory)
- D9 [How is math represented?](#math-model)
- D10 [How does accessible math work?](#math-speech)
- D11 [What does reLaTeX claim about accessibility?](#accessibility-claim)
- D12 [Who writes figure descriptions?](#figure-descriptions)
- D13 [What is the tagged PDF route?](#tagged-pdf)
- D14 [Why Go, and what is Ruby for?](#go-and-ruby)
- D15 [What does reLaTeX not do?](#not-supported)
- D16 [How are Typst layouts checked?](#typst-layout-checks)

<a id="how-built"></a>
## D1 How was reLaTeX built?

By AI coding agents. The code, its tests and its documentation, this FAQ included, were written by
Anthropic's Claude models, with smaller models taking bounded jobs. The author designed the project, set the
standing rules, decided the open questions and reviewed the results.

The rules make this work. Every change passes the same gates (build, static analysis, tests), and every
change to the conversion is verified on real papers against their PDFs by checks independent of the converter
(see [D3](#verify-against-pdf) and [D4](#independent-checks)). A check is never loosened to make a paper pass.
Every fix also adds a small, self-contained LaTeX example judged only by its visible output, failing before the
fix and passing after.

<a id="engine-lualatex"></a>
## D2 Why run LuaLaTeX instead of emulating TeX?

LaTeX documents are programs. Packages redefine each other and the same macro can print different things in
different places, so a converter that re-implements this is always one package behind. reLaTeX lets the real
engine typeset the document and collects what it needs while the engine still holds it: LuaLaTeX's callbacks
expose the typeset paragraphs, formulas and boxes before they are flattened into a PDF page.

The collector only reads. The build with it must give the same text and page images as an ordinary build
(see [D3](#verify-against-pdf)). Structure such as floats, tables, lists and headings is therefore read from what
TeX built, then verified against the PDF.

<a id="verify-against-pdf"></a>
## D3 Why verify against the PDF?

The PDF is the one artifact the author has already accepted, so every claim about the document answers to it.
The recording build must be indistinguishable from the ordinary build (same extracted text, same page
images), and the exported reading must account for the PDF's text without losing, repeating or reordering
anything. A conversion that compiles but silently drops a paragraph is the failure this guards against.

The same idea reaches the browser: the finished page is loaded in a real browser and its blocks, formulas,
links and styles are compared with the model they came from. This part needs a browser, so it
runs with `--accessible` or `--verify-browser`; the accounting for the text is part of every run.

<a id="independent-checks"></a>
## D4 Why are the checks independent of the converter?

A check that shares the converter's code shares its mistakes. The acceptance checks are written separately and
judge the export only against what TeX printed during a separate build, the math TeX built, and the ordinary
PDF. An early version re-read the author's LaTeX to know what to expect; it needed a special case for nearly
every new paper and could repeat the converter's own bugs.

Now neither the checks nor the front-matter reader parse LaTeX source. Front matter comes only from marks TeX
itself writes, every declared loss must name its exact printed text, and no check copies a rule of the
converter.

<a id="diagnostics"></a>
## D5 Why diagnostics instead of stopping?

Real documents contain things no converter reproduces exactly. Stopping on the first one gives the reader
nothing; silently approximating gives them something wrong. reLaTeX writes the export and reports each loss
as a compiler reports warnings: a stable code, one of five levels (fatal, error, alert, warning, whatever), a
message and a location. The level says how visible the loss is.

Only a conversion that cannot produce anything, such as a TeX error or no main file, is fatal. A failed
conversion leaves no misleading products: results of an earlier run are set aside with a note saying they no
longer describe the source.

<a id="trusted-sources"></a>
## D6 Is it safe to convert someone else's LaTeX?

Not by design. TeX can run Lua and read files, so the measures around a build limit accidents and do not make
hostile input safe. On Linux every TeX pass runs in a sandbox that sees only the paper, the TeX installation
and system libraries, and has no network. Where no sandbox exists (Windows), TeX's own file limits apply, and
each run records that fact as a diagnostic so the export says how it was made. reLaTeX is meant for sources
you trust.

<a id="epub3"></a>
## D7 Why is EPUB 3 the target?

A converted paper is a web document with files: HTML, MathML, SVG and raster figures, fonts. EPUB 3 is the
standard container for exactly that, with a manifest of every file, in a ZIP that reading systems and many
browsers already open. The alternatives (plain ZIP, web archives, MHTML) lack reading-system support or hide
files inside encodings.

This shapes every output: only what EPUB 3 readers support is used (MathML, SVG, PNG and JPEG, OpenType,
TrueType or WOFF fonts, no scripts in the content). The package carries accessibility metadata and a page list
that follows the PDF's page numbers, and is written to pass EPUBCheck and Ace.

<a id="export-directory"></a>
## D8 What is in an export, and why?

An export is one self-contained directory: `index.html` and the files it uses, with
relative references, so it can be zipped, served or opened from disk. The document model (`--json`) holds structure only;
figures and fonts are files beside it, and a manifest records a checksum for each.

Figures keep the names of your LaTeX figure files: `figs/plot.pdf` becomes `figs/plot.svg` for display and
stays beside it, so nothing is lost and a person can find it. Fonts are named or linked as their original
files where the licence allows, never converted or embedded as data; text is set in real browser fonts.
reLaTeX writes only the formats you asked for, replaces only what it wrote before, and never overwrites a
file or folder it does not own.

To make another format from the same TeX run, use `relatex collect` to save a bundle and
`relatex export` to read it. A bundle can be a directory or a single `.rlx` archive. It holds the
records and files needed for export, so you can repeat that step without running TeX again.

<a id="math-model"></a>
## D9 How is math represented?

Every formula is MathML built from the math lists TeX itself produced, so its layout is what the engine
decided. HTML, EPUB and Typst render from that MathML. Beside it a formula can carry TeX in two forms: your own
source, shipped only where typesetting it again with your macros gives the same MathML, and standard LaTeX
written from the MathML for places that need TeX without your preamble.

Meaning from your own macros (a macro that means norm or transpose) is carried as MathML `intent`, because a
macro you wrote is evidence that a guess is not. Where the evidence is thin, the plain reading wins.

<a id="math-speech"></a>
## D10 How does accessible math work?

Presentation MathML says how a formula looks; a speech engine has to guess what it means. reLaTeX repairs the
cheap cases in the markup (an operator name split into letters, missing function application, ungrouped
fences) and states meaning where the source makes it knowable, using MathML 4 `intent`. The result is graded
with a real screen-reader math engine on a reviewed sample, not by inspection.

Readings that cannot be derived stay yours: a macro such as `\Im` means imaginary part in one paper and image
in another, so you may give its spoken name once, in the paper's own files. A document-level default is allowed;
a mark on each occurrence is not.

<a id="accessibility-claim"></a>
## D11 What does reLaTeX claim about accessibility?

Use `--accessible` to request an accessibility assessment. reLaTeX checks structure, reading order,
math and navigation. It aims at WCAG 2.2 Level AA, PDF/UA-2 and EPUB Accessibility 1.1. The report
identifies open questions such as whether a diagram conveys its main result or a chart relies on colour.

A browser check can tell you whether a keyboard user can reach a table. It cannot tell you whether
a reader understands the column headings. Test the result with readers and their assistive technology.

<a id="figure-descriptions"></a>
## D12 Who writes figure descriptions?

You can describe figures in LaTeX or in a file beside the paper. To decide where to start, run
`relatex alt rank --html` after conversion. It lists missing or outdated descriptions and reuses
matching assessments locally. An optional AI review can flag a misleading statement or an omission.
It requires explicit upload permission and may incur charges. [Review the findings](../guide/alt-review.md#which-figures-need-attention-first)
against the picture and the point you want readers to take from it.

A ranking never approves a draft. You can accept or edit a draft yourself. A separate review process
lets you check a sample of AI judgments before approving a group. The report distinguishes that
sampled group from descriptions you reviewed individually.

<a id="tagged-pdf"></a>
## D13 What is the tagged PDF route?

Handouts are often the PDF itself, so it has to be accessible too: a structure tree, alternative texts,
MathML for formulas, language and title. LaTeX's own tagging rebuilds the document with the kernel's tagging
code, but fails for classes and packages it does not cover. reLaTeX instead tags the ordinary PDF afterwards,
from its verified model: it binds each painted glyph to its structure element and checks the position.

A page it cannot prove is reported rather than guessed. The appearance of the pages cannot change, and every
document reLaTeX can convert with its page layout can be tagged.

<a id="go-and-ruby"></a>
## D14 Why Go, and what is Ruby for?

The first implementation was Ruby. A conversion should cost little more than the one instrumented LuaLaTeX
pass it cannot avoid, and much of the layout work is per page and can run in parallel, which Ruby's global lock
prevents. The product therefore moved to Go and is now its own reference.

Ruby stays for development tools: the test harness and the independent checkers that judge the product. They
are not on the product path, so no code is shared between what is judged and what judges. The TeX side is
Lua, and there is no Python anywhere in the program; external programs (LuaLaTeX, qpdf, MuPDF, Poppler,
Chromium) are used as they are.

<a id="not-supported"></a>
## D15 What does reLaTeX not do?

- **No pdfLaTeX or XeLaTeX emulation.** A source must build under LuaLaTeX. A small compatibility layer covers
  common pdfTeX and XeTeX idioms, but a document that only works with another engine is out of scope.
- **No conversion of a document made entirely of included PDF pages.** TeX supplies no text structure
  for those pages. A paper can still contain PDF figures or an included appendix.
- **No repair of silent TeX failures.** A build that ends with an unbalanced group, or skips a missing
  `\include`, produces a PDF that does not show what the author wrote, so it is excluded rather than converted.
- **No pixel-faithful reproduction of the PDF.** The reading is verified against the PDF; fonts and layout come
  from the browser.
- **No certification.** Accessibility claims are conservative and automated; they do not replace a review
  with real screen readers.
- **No untrusted input** (see [D6](#trusted-sources)).

<a id="typst-layout-checks"></a>
## D16 How are Typst layouts checked?

Typst reflows a document to its own page geometry, so two valid typesettings of the same paper at different
line widths naturally shift line wraps, column counts and page breaks. Comparing Typst's layout coordinates
for exact equality with LuaLaTeX's would reject those harmless reflows.

Instead, the Typst checks enforce intrinsic structural properties that stay invariant across widths:
side-by-side figure panels are not collapsed into a single column or flattened into one over-wide row, author
groups keep their exact membership and reading order without stacking or flattening, and table rule checks
distinguish genuine extra rules from repeated header and closing-frame copies across page breaks.
