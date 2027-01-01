# Basics

[FAQ index](index.md)

<a id="what-it-does"></a>
## 1.1 What does reLaTeX do?

It turns a LaTeX paper, set of lecture notes, slide deck or book into HTML, EPUB, Markdown and Typst, and can
also tag the PDF for accessibility. It does not guess what your macros mean. It runs your document through
LuaLaTeX, records what TeX actually built (headings, formulas, tables, figures, links), writes the outputs, and
checks them against the PDF your normal build produces. Where it cannot be faithful it says so in a report.

Details: [Converting a paper](../guide/converting.md).

<a id="who-for"></a>
## 1.2 Who is it for?

Authors who want a web or e-book version of a paper without rewriting it. Instructors who must give students
accessible course material and write it in LaTeX. Editor users who want to click a word in the PDF and land on
that word in the source. You need a document that builds with LaTeX (most pdfLaTeX documents work unchanged); you do not need to know how
reLaTeX works inside.

Details: [Instructor walkthrough](../compliant/walkthrough.md) and [the guide](../guide/index.md).

<a id="compared"></a>
## 1.3 How is it different from pandoc, LaTeXML, tex4ht/make4ht and lwarp?

Pandoc reads LaTeX with its own parser. LaTeXML re-implements TeX's macro processing in Perl. tex4ht/make4ht adds
hooks to a TeX run and reads what they write; lwarp loads a package that makes LaTeX print HTML. reLaTeX also
runs the real LuaLaTeX build, but it records the typeset result and then checks its export against the PDF.

Which to prefer: pandoc for simple documents and many output formats; LaTeXML for converting large archives (arXiv uses it for its HTML papers); tex4ht or lwarp if you already use them and they work for your document;
reLaTeX when you need output checked against your PDF, accessibility reports or word-level SyncTeX.

Details: [Why LuaLaTeX](../why-lualatex.md).

<a id="licence"></a>
## 1.4 Is it free, and under what licence?

Yes. The program is free software under the GPL-3.0 or later. If you let a model service draft figure descriptions, that service
may charge you; you choose it and bring your own key. The TeX files it adds to your build (the `tex/`
directory) are under the LaTeX Project Public License 1.3c. Third-party notices are in the repository.

Details: [the project page](https://github.com/sarielhp/relatex).
