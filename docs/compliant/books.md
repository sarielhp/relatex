[Walkthrough](walkthrough.md) · [Overview](README.md) · [Beamer Slides](slides.md) · [Notes & Homeworks](notes-and-homeworks.md) · **Books** · [Reference Manual](../guide/index.md)

# Quickstart: Multi-Chapter Course Notes & Textbooks

For documents with `\chapter` (`book`, `report`, or `memoir`, e.g. `notes.tex`).

> **Official UIUC guidance:** [Documents Guide](https://digitalaccessibility.illinois.edu/guides/documents) · [CITL Math Accessibility Guide](https://citl.illinois.edu/math-accessibility-guide).

## Run it

From the folder holding `notes.tex`:

```sh
relatex notes.tex --accessible
```

`relatex` automatically splits the HTML into a navigable site (`html/index.html`, `front.html`, `chapter-01.html`, `chapter-02.html`, linked index, cross-chapter `\ref`/`\cite` links, plus `notes.epub` and `notes-tagged.pdf`).

## Reviewing many figures and tables at scale

For a long book with dozens of open items, generate a visual review page:

```sh
relatex lint --accessibility . --main notes.tex --review-page review/
```
Open `review/index.html` in your browser to see every open item with surrounding source, its rendered figure, and a PDF page crop.

For figure alt text across many figures, see [Figure alt text](alt-text.md) (or the [Figure descriptions reference](../guide/figure-descriptions.md) for optional vision-model drafting).

## Finish up

1. Close the open items using [The 4 Author Tasks](author-tasks.md).
2. Re-run `relatex notes.tex --accessible` (unchanged TeX stages are cached, so rebuilds after editing `relatex/alt.toml` are fast).
3. Follow [Publishing](publishing.md) and keep the entire `html/` directory together.

---
**Back:** [Step-by-Step Walkthrough](walkthrough.md) · **Full technical details:** [Books reference](../guide/books.md) · [EPUB reference](../guide/epub.md)
