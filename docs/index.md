---
title: "reLaTeX: your LaTeX as an accessible web page"
body: home
description: Turn your LaTeX into accessible web pages, EPUB, tagged PDF, Markdown and Typst, checked against your own PDF.
---

# Your LaTeX as an accessible web page

reLaTeX turns an unchanged LaTeX paper, set of lecture notes, slide deck or book into a web page with real formulas,
an EPUB, a tagged PDF, Markdown and Typst. It runs LuaLaTeX, records what TeX built, and checks the result against your own PDF.
{: .lead}

[Install](guide/install.md){: .button .first} [See an example](example/index.md){: .button} [Help for instructors](compliant/walkthrough.md){: .button}

```sh
relatex paper.tex --accessible
```

One command writes the web page, the EPUB, the tagged PDF and a report of what each of them reaches and what only you can still supply.
It is free software, it runs on your own computer, and your source files are never changed.

<div class="pair">
<figure><img src="example/shots/pdf.png" alt="The first page of a short LaTeX article as a PDF: title, abstract, a section with a tree diagram, a table with four rows, and a theorem." width="700" height="906"><figcaption>The PDF that LaTeX makes</figcaption></figure>
<figure><img src="example/shots/web.png" alt="The same article as a web page: the same title, abstract, diagram and table, in the same order, set in one column as wide as the window." width="700" height="906"><figcaption>The web page reLaTeX makes from it (<a href="example/files/html/index.html">open it</a>)</figcaption></figure>
</div>

## Who it is for

<ul class="cards">
<li><h3>Instructors</h3><p>You write course material in LaTeX and it has to be accessible. The walkthrough says what to run, what to fix, and when you are done.</p><p><a href="compliant/walkthrough.html">Walkthrough in five steps</a></p></li>
<li><h3>Authors</h3><p>You want a web page or an e-book of a paper without rewriting it, and you want to know what was lost, if anything.</p><p><a href="guide/first-conversion.html">Your first conversion</a></p></li>
<li><h3>Readers</h3><p>Somebody gave you a page, an EPUB or a PDF made by reLaTeX. Here is how to read it with a screen reader, and how to hear the formulas.</p><p><a href="guide/reading.html">Reading the result</a></p></li>
<li><h3>Editor users</h3><p>Click a word in the PDF and land on that word in the source, not only on its line.</p><p><a href="demo/sync/">Live demo</a> and <a href="guide/rlx.html">how to set it up</a></p></li>
</ul>

## What you should know first

- **Your document must build with LuaLaTeX without errors.** Most pdfLaTeX documents do, unchanged ([engines](guide/engines.md), [why LuaLaTeX](why-lualatex.md)).
- **It runs on Linux and on Windows.** On a Mac it needs a Linux virtual machine ([installing by hand](guide/install-manual.md)).
- **Some things only you can supply:** mostly descriptions of your figures. The report lists them with their place in your source.
- **It starts from LaTeX.** It does not convert Word files, scans or a PDF without its source ([what is covered](compliant/scope.md)).
- **Nothing is uploaded** unless you set up a model for drafting figure descriptions and allow it for a paper ([what leaves your computer](guide/privacy.md)).

## Where to go next

- [Questions and answers](faq/index.md), among them [how it differs from pandoc, LaTeXML and tex4ht](faq/basics.md#compared)
- [The guide](guide/index.md) and [all pages](all-pages.html)
- [What is new](whats-new.md)
- [Source code and releases on GitHub](https://github.com/sarielhp/relatex), and [where to report a problem](https://github.com/sarielhp/relatex/issues)
