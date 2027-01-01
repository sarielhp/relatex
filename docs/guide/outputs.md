# What reLaTeX writes

**Where.** The formats you asked for go to the directory you run reLaTeX in (not the paper directory, when the
two differ), each in its own entry: `html/`, `markdown/`, `typst/`, `NAME.epub`, `NAME-tagged.pdf` (the tagged PDF
of `--pdf-ua`, named so that it never replaces the PDF you build with `rlx` or LuaLaTeX), `json/`, `json-gz/`, `pdf/`,
`typst-layout/`. Nothing else appears there, not even a hidden file: with `--typst` the directory gains `typst/` and
nothing more. (`--pdf-ua` alone, without a page, also writes its report, `NAME-accessibility.html`.) `--output DIR` writes `DIR/html`, `DIR/markdown` and so on instead. reLaTeX keeps the list of the entries
it wrote in the project cache (one list per output directory), replaces exactly those on the next conversion and never
touches anything else; if an entry it is about to write exists and is not one of its own (an `html/` of yours), the
conversion stops at once, names the entry and `-o` as the way out, and deletes nothing. An `output/` directory of
an earlier reLaTeX is left as it is.

The full product (the document bundle, the layout, the records, every format, the files the next conversion reuses)
is kept in the project cache, `~/.cache/relatex/p/<8-hex>/product/`, and the run report names it
(`product`; `outputs` lists the deliverables). `--product DIR` writes it to DIR instead, and then writes no output
directory unless `-o` is also given. `relatex alt`, `lint` and `tag-pdf` read the
last product from the cache.

**The directory you run in** after `relatex --html --epub --typst` (your own files stay as they are):

```text
sums/
  sums.tex                 your source
  html/                    the reading page: index.html, preview.js, fonts/, figs/ (and accessibility.html with --accessible)
                           (a book: the contents page is index.html, one file per chapter beside it)
  sums.epub                the EPUB 3 package
  typst/                   the Typst project (main.typ, references.bib, chapters/, figs/, support/)
```

**The product** (in the project cache, or `--product DIR`) holds all of it and more:

```text
product/
  index.html, preview.js, fonts/, figs/   the reading page at the top
  sums.pdf                 the PDF LuaLaTeX built
  html/ markdown/ epub/ typst-source/ ...   one directory per format written
  document.json.gz         the document bundle every format is made from
  layout/                  the bundle's page layout, one file per chapter or page range
  accessibility.json       the accessibility measurement (with --verify-browser)
  browser-verification.json  what the browser checked (with --verify-browser)
  manifest.json            every file with its SHA-256
```

Each format directory of the product has an `export.json` with its status and losses.
Figures are files under `figs/`,
named after the LaTeX source they came from. A figure's original, for example the source PDF,
stays beside the SVG or PNG the page shows. A book adds one file per chapter at the top level ([Books](books.md)). Every page at the top
level finds the files it loads beside it; reLaTeX checks this before it publishes. The bookkeeping files of a product
(`provenance.json`, and `stage.json` in a format directory) and the `run.json` of an attempt are described in [How it works](how-it-works.md#bookkeeping-files-of-a-product).

## What each format holds

**HTML.** A folder that needs nothing else: open its `index.html` from disk, no server needed. To publish it, copy the whole folder
`html/`, because the page loads `preview.js`, `fonts/` and `figs/` beside it. It follows your system's light or dark
setting; the button at the top right switches between the light theme (the PDF's colours) and
the dark one, and the browser remembers the choice. Resolved targets are linked, with hover
previews. Unresolved references and unverified citations can print as plain text. Formulas are MathML, which current browsers render natively.

**EPUB** (`--epub`). The reading page as an EPUB 3 package: XHTML with MathML, the figures the
page shows (not their originals), the fonts, and a navigation document. It has no scripts, opens
in the light palette (reading systems bring their own night mode), and carries EPUB Accessibility
1.1 metadata ([Accessibility](accessibility.md)). A paper is split into one content document per
top-level section when its links allow it. A book splits at chapters. Package bytes depend on the
build inputs and date. The modification date uses a valid
`SOURCE_DATE_EPOCH` first, then the PDF's creation date, then a fixed fallback.

**Markdown.** Inline formulas are your own TeX (`$n \ge 1$`) where reLaTeX could typeset it again
and get the same formula; otherwise TeX derived from the MathML, or the MathML itself. Tables,
the title block and some formulas stay as embedded HTML. HTML and EPUB use verified author TeX
for meaning too. A macro for norm, transpose or absolute value can give the formula MathML intent.
Checking author TeX takes another typesetting run. It took about 10 s in one 480-formula example.
`--no-author-math` skips that work. Markdown uses derived TeX where available and MathML otherwise.

**Typst** (`--typst`). See the [design FAQ](../design-faq.md#typst-markdown) for what it
keeps. `--compile-typst` also compiles it with the `typst` program to `main.pdf`, and fails the
conversion if that fails.

## Browser verification

`--verify-browser` loads the finished page offline in a Chromium-based browser and checks that its blocks,
formulas, references and notes are in the page and render; it also runs axe-core for the
accessibility report. The result is `browser-verification.json` and `accessibility.json`. Without
a configured endpoint, reLaTeX starts a local browser. On Linux it looks for Chromium and then
Google Chrome in `/usr/bin`. Set `RELATEX_CHROMIUM` or `tools.browser` for another executable.
Set `browser.endpoint` for remote Chrome ([Configuration](configuration.md#browser)). If no browser
can be reached, the export is still published, with the diagnostic `browser.unverified`.

A page that runs, loads or leads to anything unsafe is never published. A safe page that differs from the
document is published, and the diagnostic `browser.page_differs` names the difference. Please check that place
in the page, and [report it](https://github.com/sarielhp/relatex/issues): it is a fault of reLaTeX.

## SyncTeX files

reLaTeX can write a SyncTeX file beside the PDF, so a PDF viewer can jump between the PDF and your
source:

- `--synctex`: built from reLaTeX's own word map; the most precise, down to the word and column;
- `--synctex-native`: the file TeX recorded, retargeted to the packaged sources;
- `--no-synctex`: none (the default for `relatex`).

`--publish` copies the PDF, the SyncTeX file and the `.bbl` beside your main file, as latexmk
does.

More on click-to-source: [Word-level SyncTeX and rlx](rlx.md).
