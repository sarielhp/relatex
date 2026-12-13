[Walkthrough](walkthrough.md) · [Start](README.md) · **Beamer Slides** · [Notes & Homeworks](notes-and-homeworks.md) · [Books](books.md) · [Reference Manual](../guide/index.md)

# Quickstart: Beamer Lecture Slides

Official guidance: [CITL Document Accessibility Guides](https://citl.illinois.edu/document-accessibility-guides).

## Run it

From the folder holding `slides.tex`:

```sh
relatex slides.tex --accessible
```

Several decks in one folder: see [several files in one folder](walkthrough.md#several-files-in-one-folder).

## What to check

- Every slide has a frame title; each title becomes a heading. Untitled frames continue the previous slide.
- Open `html/accessibility.html` and close any open items with the [four author tasks](scope.md#the-four-things-only-you-can-supply).
- Details of what is kept and dropped (handout mode, decoration, columns): [slides reference](../guide/slides.md).

## What to fix: `\only` and `\alt`

Where a frame swaps content in place (`\only<1>{A}\only<2>{B}` or `\alt<1>{A}{B}`), the export shows both `A` and `B` (or only `A`). Add `handout:` selectors so students see only the final state:

```latex
\only<1| handout:0>{Temporary step}
\only<2| handout:1>{Final result}
```

Decks using `minted` must switch to `listings`.

**Done when** the report lists no open items; then [publish](publishing.md).
