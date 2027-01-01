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

Open a terminal in the paper's folder and run `relatex paper.tex`. That writes a web page (`html/`), an
EPUB and Markdown. Name a format to get only that one (`--html`), or use `--all` for every format, or `--accessible` for HTML, EPUB and tagged PDF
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

<a id="macos"></a>
## 2.7 Does it run on a Mac?

Not directly. The conversion needs Linux or Windows; on a Mac, use a Linux virtual machine and copy the finished files out of it. The results
can be read on any Mac, iPhone or iPad.

Details: [Installing by hand](../guide/install-manual.md#macos).

<a id="bibliography"></a>
## 2.8 Do I have to run BibTeX or Biber first?

No. reLaTeX builds your document as often as it needs, and runs BibTeX, Biber and the index program in between.
`relatex doctor paper.tex` says which of them your document needs and whether it is installed.

Details: [`relatex doctor`](../guide/doctor.md).

<a id="many"></a>
## 2.9 Can I convert all files of a course at once?

With a small loop, yes. The page on many files has one for Linux and one for Windows, and says how to see which documents still need work.

Details: [Many files, Makefiles and CI](../guide/many-files.md).

<a id="publish"></a>
## 2.10 How do I put the page on my web site?

Copy the whole folder `html/`, with everything in it, and link to its `index.html`. It needs nothing else: no server program, no
files from other sites. For a course page, see the steps for Canvas.

Details: [Publishing](../compliant/publishing.md).
