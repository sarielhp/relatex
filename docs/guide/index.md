# reLaTeX reference manual

reLaTeX turns a LaTeX source into documents a reader can use on a screen: a reading page in the
browser, an EPUB book, Markdown, Typst, and a JSON model of the document. This is the detailed
reference manual for commands, outputs, diagnostics, and configuration.

> Looking for a plain, step-by-step walkthrough without command-line manuals?
> Start with the [Step-by-Step Walkthrough for Instructors](../compliant/walkthrough.md) or the [Course Accessibility Compliance](../compliant/README.md) checklist.

## Reference pages

### Install & setup
- [Installing reLaTeX](install.md): packages per platform, building, `relatex doctor`, first conversion.
- [Windows](windows.md): installing on Windows (scoop or zip, TeX Live, MuPDF 1.28.x), `relatex doctor`, and known limits.
- [`relatex doctor`](doctor.md): programs reLaTeX needs and what a missing one costs.
- [Configuration](configuration.md): `config.jsonc`, `relatex/config.jsonc` and environment variables.

### Formats & commands
- [Converting a paper](converting.md): inputs, outputs, formats, caching, and `rlx` mode.
- [Books](books.md): documents with `\chapter`, split into one file per chapter, contents page, linked index.
- [Slides](slides.md): Beamer decks, handout mode, one section per frame.
- [EPUB](epub.md): EPUB 3 package, books as chapters, checking with EPUBCheck and Ace.
- [Tagged PDF](tagged-pdf.md): `relatex tag-pdf`, PDF/UA-2, and how far it goes.
- [Markdown and Typst](markdown-typst.md): where they go, math and figures, `--compile-typst`, `relatex bibclean`.
- [Word-level SyncTeX and rlx](rlx.md): word-level positions for compatible viewers, `rlx` as latexmk, `relatex synctex`, `relatex sync`.
- [pdfLaTeX and XeLaTeX sources](engines.md): how sources written for another engine are built.
- [All features](features.md): everything reLaTeX does, grouped, with where each is described.

### Accessibility & review reference
- [Accessibility](accessibility.md): detailed reference for automated claims, checks, and source lint items.
- [Worked accessibility example](accessible-document.md): full technical walkthrough on a minimal sample paper.
- [Figure descriptions](figure-descriptions.md): full reference for `relatex/alt.toml`, model drafting, review, and LaTeX keys.

### Diagnostics & internals
- [Diagnostics](diagnostics.md): the five levels and what each code means.
- [The document model](document-model.md): `document.json`, its schemas, `validate`, `inspect`, `export`.
- [Troubleshooting](troubleshooting.md): failed conversions, where the logs are.

## The outputs

| Output | File | Use it for |
|---|---|---|
| Reading page | `html/index.html` | Reading on a screen. Reflows to any width, formulas in MathML, links to resolved references, citations and footnotes, hover previews of the targets, a dark and a light theme. |
| EPUB 3 | `NAME.epub` (with `--epub`) | E-readers and library systems. The same content as the page, without scripts, in the light palette, with EPUB accessibility metadata. |
| Markdown | `markdown/document.md` | Pasting into notes, wikis, or tools that read Markdown. Formulas are your own TeX where reLaTeX could verify it. Tables and some structure stay as embedded HTML, so it reads best in a viewer that renders HTML inside Markdown. |
| Typst | `typst/main.typ` (with `--typst`) | Continuing to edit the paper in Typst. It carries editable labels and cross-references where possible. Other references and citations can keep their printed text. |
| JSON | `json/document.json` (with `--json`) | Programs. `document.json.gz` is the bundle the other formats are made from; `relatex export` turns it into any format later. |
| PDF | `NAME.pdf` in the product (the project cache) | The ordinary PDF LuaLaTeX built from your source. `--pdf-ua` writes a separate tagged copy as `NAME-tagged.pdf` in the output directory. |

`--pdf` and `relatex reconstruct` make a separate PDF from the recorded page graphics. This
reconstruction is a development aid and loses text search.

## How the checking works

reLaTeX reads the document from the typeset result.

1. **It builds your paper twice.** Once exactly as you would (the *ordinary* build), and once
   with reLaTeX's recording packages loaded (the *instrumented* build). The recording packages
   watch TeX typeset: every glyph with its font and position, which paragraph, heading, list,
   table, footnote or theorem it belongs to, every label and reference, and each formula as
   MathML (through `luamml`). Both builds must compile and settle. A stable unresolved reference or citation can be
   exported as it printed, with a diagnostic.
2. **It reads the document from what was typeset**, not from your source text. Reading order,
   numbering, references and citations are what the PDF shows.
3. **It checks the result.** Each output is written from that one document, which is checked
   against its schemas. The bundle is validated before export. With `--verify-browser`, a browser (Chromium, locally or remote) loads
   the page offline and checks that the blocks, formulas, references and notes survived into the
   page and render; it also runs the axe-core accessibility checker in both themes.
4. **What it could not reproduce, it reports.** Instead of stopping, reLaTeX writes the export
   and lists each loss as a diagnostic with a level, from `error` (content lost) down to
   `whatever` (informational). See [Diagnostics](diagnostics.md).

The run report says what was and was not verified. A normal conversion is reported as
`"qualified": false` and its formats as `generated_unverified` or `compiled_unverified` if compiled. The full comparison against the
ordinary PDF (that recording did not change it, that every word and formula of the PDF is in the
page, read by checkers written independently of the converter) is the project's acceptance
suite, run by the developers on test papers. It is not part of `relatex` itself.

The fonts in the reading page are your paper's own fonts where their files can be linked, and
browser fonts otherwise. The page is a faithful reading copy, not a picture of the PDF: line
breaks, page breaks and exact spacing are the browser's.

## What reLaTeX does not do

- It does not build with pdfLaTeX or XeLaTeX. Everything is built with LuaLaTeX; sources written
  for the other engines get a small compatibility layer when they need one
  ([details](engines.md)).
- It does not run shell escape: `minted`, `pythontex` and similar packages do not work.
- On Linux the TeX sandbox blocks network access. A local build can read configured TeX and
  bibliography search paths. See [Converting a paper](converting.md#your-tex-search-path-texinputs)
  and [Windows](windows.md#known-limits).
- It does not certify accessibility. It measures it and reports the open items
  ([details](accessibility.md)).
- It does not edit your source.
