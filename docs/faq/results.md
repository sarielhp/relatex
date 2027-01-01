# The results

[FAQ index](index.md)

<a id="correct"></a>
## 3.1 How do I know the conversion is right?

In every conversion the text of the PDF must be accounted for, in order, with nothing lost or repeated. What could not be
reproduced is listed in the report, so a quiet run means no known loss. Two further checks need a browser and run when you ask:
`--accessible` (or `--verify-browser`) loads the finished page and compares it with what was exported, and `relatex verify`
compares the words, pictures, links and formulas of the page with the PDF. It is still worth reading the HTML once.

Details: [Diagnostics](../guide/diagnostics.md) and [the design FAQ](design.md#verify-against-pdf).

<a id="diagnostics"></a>
## 3.2 What do the warnings and errors mean?

Each message has a code, a level and a place. The levels run from "fatal" (nothing could be written) through
"error" (the output says something your paper does not), "alert" (everything is there, but a reader notices the difference) and "warning" down to "whatever"
(information only). Most conversions end with a few warnings, which do not stop the export. The guide explains
common ones and what to change in your source.

Details: [Diagnostics](../guide/diagnostics.md).

<a id="looks-different"></a>
## 3.3 Why doesn't the HTML look exactly like my PDF?

The HTML reflows to the reader's window and sets the text in your paper's fonts where their licence allows it, otherwise in the browser's, so line breaks, page breaks and spacing
differ. The content, order, numbering, formulas and links should match; the PDF's page numbers are marked
in the text. Markdown and Typst do not reproduce the pages either.

Details: [Markdown and Typst](../guide/markdown-typst.md) and [EPUB](../guide/epub.md).

<a id="content"></a>
## 3.4 What happens to my figures, tables and equations?

Equations become MathML, which browsers and screen readers read. Tables stay tables, with header cells chosen
from how you typeset them. Figures are kept as files named after your LaTeX figure files: an SVG or PNG for display,
with your original file beside it. Something that cannot be converted is reported, not silently turned into a
picture of text.

Details: [What reLaTeX writes](../guide/outputs.md) and [the document model](../guide/document-model.md).

<a id="editing"></a>
## 3.5 Can I edit the result?

You can edit the files, but the better route is to change the LaTeX and convert again, since each conversion
replaces what it wrote earlier. The Typst and Markdown outputs are meant to read like source and are the
easiest to take over by hand. reLaTeX never edits your `.tex` files; hints and figure descriptions live in a
`relatex/` folder beside the paper.

Details: [Markdown and Typst](../guide/markdown-typst.md) and [Configuration](../guide/configuration.md).

<a id="books-slides"></a>
## 3.6 Does it handle books and Beamer slides?

Yes. A book becomes a contents page plus one file per chapter, with the index linked. A Beamer deck is read in
handout form, one page per frame, so overlays do not repeat text. Some Beamer features, such as non-cumulative
overlays, are not handled yet.

Details: [Books](../guide/books.md) and [Slides](../guide/slides.md).
