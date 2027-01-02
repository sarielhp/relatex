# What you get

The formats and features of reLaTeX, grouped, with a link to the page that describes each.
For how it works inside, see [How it works](how-it-works.md).

## Outputs

- **HTML with MathML**, one reading page, or one page per chapter for a book ([converting](converting.md)).
- **EPUB 3** packages with navigation and page list ([EPUB](epub.md)).
- **Markdown and Typst**, math as the TeX you wrote where it is proved to match ([Markdown and Typst](markdown-typst.md)).
- **Tagged PDF** (PDF/UA-2) from the same model, the pages unchanged ([tagged PDF](tagged-pdf.md)).
- **A JSON document model**, the structure for other tools, with `validate`, `inspect` and `export`
  ([document model](document-model.md)).
- **Long derivations** fold on request: the page shows the start and the end, and a click shows every step (`--fold-steps`, [configuration](configuration.md)).
- **Long formulas** open on request: a button in the text shows one on lines of its own, and a display wider than the window breaks into its steps (`--open-formulas`, [configuration](configuration.md)).
- **Books** split into chapters, and **Beamer decks** as one section per frame ([books](books.md), [slides](slides.md)).
- Only the formats you ask for are written, in the directory you run reLaTeX in or under `-o DIR`; nothing else lands
  there ([what reLaTeX writes](outputs.md)).

### Files per output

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


## Accessibility

- Web page and EPUB aimed at WCAG 2.2 Level AA, the tagged PDF at PDF/UA-2, with a claim per output made only
  when its checks pass, measured in a browser with `--verify-browser` ([accessibility](accessibility.md)).
- `relatex lint` lists what only the author can supply (a language, a figure's meaning, a table's header row)
  at its file and line ([accessibility](accessibility.md#2-lint-what-is-open-in-your-source)).
- `relatex alt` drafts figure descriptions for your review and keeps the accepted ones in `alt.toml`
  ([figure descriptions](figure-descriptions.md)).

## Your macros

- `relatex macros` lists the macros a paper defines: where, how often each is used, and which nothing uses
  ([command reference](command-reference.md)).
- `relatex demacro` writes a copy of the paper without its simple and unused macros (with `--one-version`, also without the versions behind a switch that you do not build), and builds both to show that the PDF is the same
  ([command reference](command-reference.md)).

## SyncTeX and building

- **Word-level SyncTeX**: a click can land on the word when the viewer passes the column and the source range is known ([word-level SyncTeX and rlx](rlx.md)).
- **`rlx`** builds the PDF and its SyncTeX file like `latexmk` ([rlx](rlx.md#rlx)).
- `relatex synctex` gives a PDF another tool built the word-level file; `relatex sync` answers the lookups
  from the command line ([rlx](rlx.md)).
- `relatex demo-sync` writes a page with the paper beside its LaTeX source, a click on a word finding the other ([the demo](https://sarielhp.github.io/relatex/demo/sync/)).
- Sources written for pdfLaTeX or XeLaTeX build under LuaLaTeX, with fallbacks for what does not
  ([pdfLaTeX and XeLaTeX sources](engines.md)).
- On Linux, TeX runs in a bubblewrap sandbox without network ([doctor](doctor.md)).
- A second conversion reuses the stages whose inputs did not change, so an unchanged paper can skip those stages ([reruns](reruns.md)); `relatex replay` continues an earlier attempt.

## Diagnosing

- **Diagnostics in the style of a compiler**: what cannot be reproduced is reported with its severity, never
  dropped silently ([diagnostics](diagnostics.md)).
- **`relatex doctor`** lists the programs reLaTeX starts, what a missing one costs and how to install it;
  `relatex doctor PAPER` lists the classes and packages a paper needs that TeX Live lacks ([doctor](doctor.md)).
- `relatex capabilities` prints what this build implements.

## Setup and tools

- Settings in a global and a per-paper configuration file, shown by `relatex config` ([configuration](configuration.md)).
- `relatex bibclean` cleans `.bib` files for Typst's bibliography engine ([Markdown and Typst](markdown-typst.md)).
- Shell completion (`relatex completion`) and a manual page (`relatex manpage`).
- `try_arxiv` downloads arXiv papers and converts them, to try reLaTeX on real sources.
- Conversion runs on Linux and [Windows](windows.md). On macOS, use a Linux virtual machine
  ([installation](install-manual.md#macos)).

## What reLaTeX does not do

- It does not build with pdfLaTeX or XeLaTeX. Everything is built with LuaLaTeX; sources written
  for the other engines get a small compatibility layer when they need one
  ([pdfLaTeX and XeLaTeX](engines.md)).
- It does not run shell escape: `minted`, `pythontex` and similar packages do not work.
- On Linux the TeX sandbox blocks network access. A local build can read configured TeX and
  bibliography search paths. See [TeX search paths](texinputs.md)
  and [Windows](windows.md#known-limits).
- It does not certify accessibility. It measures it and reports the open items
  ([the accessibility workflow](accessibility.md)).
- It does not edit your source.
