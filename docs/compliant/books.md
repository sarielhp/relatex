[Walkthrough](walkthrough.md) · [Start](README.md) · [Beamer Slides](slides.md) · [Notes & Homeworks](notes-and-homeworks.md) · **Books** · [Reference Manual](../guide/index.md)

# Quickstart: Multi-Chapter Course Notes & Textbooks

For documents with `\chapter` (`book`, `report` or `memoir`). Official guidance: [Documents Guide](https://digitalaccessibility.illinois.edu/guides/documents).

## Run it

From the folder holding `notes.tex`:

```sh
relatex notes.tex --accessible
```

reLaTeX splits the HTML into one linked page per chapter, with a contents page, index and cross-chapter links. File names and checks: [books reference](../guide/books.md).

## What to check

- Open `html/index.html` and follow the links through a chapter or two.
- Open `html/accessibility.html`. With dozens of open items, build a visual review page:

```sh
relatex lint --accessibility . --main notes.tex --review-page review/
```

Open `review/index.html` to see each item with its source, rendered figure and PDF page crop. Many figures: [figure alt text](alt-text.md).

## What to fix

Close the open items with the [four author tasks](scope.md#the-four-things-only-you-can-supply), then convert again (unchanged stages are cached, so reruns are quick).

**Done when** the report lists no open items; then [publish](publishing.md) and keep the whole `html/` directory together.
