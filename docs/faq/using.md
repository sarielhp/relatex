# Using reLaTeX

[FAQ index](index.md)

<a id="requirements"></a>
## 2.1 What do I need installed?

A TeX Live installation with LuaLaTeX, plus a few free command-line tools (MuPDF, Poppler, qpdf, and on Linux
bubblewrap). Chromium is needed for the browser checks behind `--accessible`, and veraPDF for the tagged-PDF
claim. On Linux conversions run in a sandbox; Windows has a native build. Run `relatex doctor` to see what is
missing and how to install it. Readers of the finished HTML or EPUB need nothing.

Details: [Installing](../guide/install.md) and [doctor](../guide/doctor.md).

<a id="convert"></a>
## 2.2 How do I convert my paper?

Open a terminal in the paper's folder and run `relatex paper.tex`. That writes Markdown and HTML into `markdown/`
and `html/`. Add `--epub` for an EPUB, `--all` for every format, or `--accessible` for HTML, EPUB and tagged PDF
with an accessibility report. Your source files are never changed.

Details: [Converting a paper](../guide/converting.md).

<a id="other-engines"></a>
## 2.3 My paper builds with pdfLaTeX or XeLaTeX. Will it work?

Usually. Most sources written for those engines also build under LuaLaTeX. For the common leftovers (pdfTeX and
XeTeX primitives, some font set-ups) reLaTeX retries with a small compatibility layer and records that it did.
A document that really needs another engine, or shell escape such as `minted`, is not supported.

Details: [pdfLaTeX and XeLaTeX sources](../guide/engines.md).

<a id="overleaf-arxiv"></a>
## 2.4 Does it work with Overleaf projects or arXiv sources?

Yes, locally. Download the Overleaf project or the arXiv source and give reLaTeX the folder or the ZIP file:
`relatex paper.zip`. If several `.tex` files could be the main one, it follows arXiv's own marks, and you can
name the file with `--main`. It does not connect to either service.

Details: [Converting a paper](../guide/converting.md).

<a id="time"></a>
## 2.5 How long does a conversion take?

Longer than a normal LaTeX build: it builds the document at least twice (the ordinary build
and the recording build) and then writes and checks the outputs. The exact time depends on the document and on
which outputs you choose; browser checks and tagged PDF add time, and books take much longer than papers. An
unchanged paper can reuse earlier stages.

Details: [Converting a paper](../guide/converting.md) and [reruns and the cache](../guide/reruns.md).

<a id="editor"></a>
## 2.6 Can I use it from my editor while I write?

Yes. `rlx` works like latexmk: it builds the PDF and a word-level SyncTeX file beside it. An editor or viewer
that reads SyncTeX can then jump from a clicked word to its place in the source and back, not just to a line.
Whether the column reaches your editor depends on the viewer.

Details: [Word-level SyncTeX and rlx](../guide/rlx.md).
