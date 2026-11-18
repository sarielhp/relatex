# reLaTeX

reLaTeX extends LuaLaTeX: it runs your unchanged document through LuaLaTeX, records what TeX typesets,
and from that record provides:

- **Export** to [HTML](guide/converting.md), [EPUB 3](guide/epub.md), [Markdown and Typst](guide/markdown-typst.md),
  [tagged PDF](guide/tagged-pdf.md) and a [JSON document model](guide/document-model.md), for papers,
  [books](guide/books.md) and [slides](guide/slides.md).
- **Accessibility**: accessible web pages, EPUB and PDF, with a claim for each output made only when its checks
  pass ([accessibility](guide/accessibility.md)).
- **Word-level SyncTeX**: click a word in the PDF and land on that word in the source, and back
  ([word-level SyncTeX and rlx](guide/rlx.md); a [click-to-source demo](demo/sync/)).
- **And more**: `relatex doctor`, diagnostics instead of silent loss, figure descriptions, incremental
  rebuilds ([all features](guide/features.md)).

Because every export comes from what TeX typeset, it says what your PDF says.

> **Requirements.** The paper must compile on **LuaLaTeX with no errors**. Papers that work only with
> xelatex, pdflatex or latex are not supported. Why: [why reLaTeX needs LuaLaTeX](why-lualatex.md).

## Read more

- [User guide](guide/index.md)
- [Design FAQ](design-faq.md)
- [Source code and releases](https://github.com/sarielhp/relatex)
