[Walkthrough](walkthrough.md) · [Overview](README.md) · **Beamer Slides** · [Notes & Homeworks](notes-and-homeworks.md) · [Books](books.md) · [Reference Manual](../guide/index.md)

# Quickstart: Beamer Lecture Slides

> **Official UIUC guidance:** [CITL Document Accessibility Guides](https://citl.illinois.edu/document-accessibility-guides) · [Make Your Course Accessible](https://citl.illinois.edu/make-your-course-accessible).

## Run it

From the folder holding `slides.tex`:

```sh
relatex slides.tex --accessible
```
*(Several slide decks in one folder? Add `-o out-lec03` on both runs, open `out-lec03/html/accessibility.html`, and finish one deck before converting the next. Do not pass `-o` to `relatex lint` or `relatex alt review`.)*

## What happens automatically

- Builds in Beamer **`handout` mode**, so `\pause`, `\item<2->`, `<+->`, and `\uncover<2->` flatten to the completed frame.
- Turns each `\frametitle{...}` (or `\begin{frame}{Title}`) into a top-level HTML heading. Untitled frames continue the previous frame's section, and Beamer `\section` commands are not exported as headings—give every slide a frame title.
- Strips decorative slide elements (logos, footlines, navigation symbols) and linearises `columns` left-to-right.

## One Beamer gotcha: `\only` and `\alt`

When a frame replaces content in place (`\only<1>{A}\only<2>{B}` or `\alt<1>{A}{B}`), Beamer handout mode prints *both* `A` and `B` (or only `A`). Add `handout:` selectors so students see only the final state:

```latex
\only<1| handout:0>{Temporary step}
\only<2| handout:1>{Final result}
```

## Finish up

1. Open `html/accessibility.html` (or `out-lec03/html/accessibility.html`). If items remain, run `relatex lint --accessibility . --main slides.tex` and close them using [The 4 Author Tasks](author-tasks.md).
2. Re-run `relatex slides.tex --accessible` (with `-o out-lec03` if used), then follow [Publishing](publishing.md).

**Won't build?** Decks using `minted` (shell escape) must switch to `listings`; run `relatex doctor slides.tex` to check missing packages.

---
**Back:** [Step-by-Step Walkthrough](walkthrough.md) · **Full technical details:** [Slides reference](../guide/slides.md)
