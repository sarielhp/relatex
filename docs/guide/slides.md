# Slides (Beamer)

reLaTeX converts a Beamer deck into a reading page with one section per frame. It is meant for
lecture slides that students read, search and listen to, not for presenting: the result has no
slide layout and no overlays.

```sh
cd ~/courses/lecture3     # holds talk.tex
relatex talk.tex --accessible   # HTML, EPUB, tagged PDF and accessibility check
# or plain HTML + Markdown only:
relatex
```

For a short instructor quickstart, see [Quickstart: Beamer Slides](../compliant/slides.md). See [what is not done yet](#not-done-yet).

## What each frame shows in handout mode

reLaTeX builds the deck in Beamer's **handout mode**: before your main file it passes
`\PassOptionsToClass{handout}{beamer}`. Beamer decides which overlay content to print.
A frame can span several handout pages with `allowframebreaks`. reLaTeX reads the handout PDF
(`talk.pdf` in the product).

For the usual cumulative overlays this is exactly the last slide of the frame: `\pause`,
`\item<2->`, `<+->`, `\uncover<2->`, `\visible<2->`, `\onslide<2->` all end with everything
visible.

You keep control with Beamer's own `handout:` overlay specifications, which you may already use
for printed handouts. For example `\only<1| handout:0>{...}` hides that material in the export.

A deck whose class options already choose a static mode (`handout` or `trans`) is built as it is.
A deck that puts several frames on one sheet with `pgfpages` (`\pgfpagesuselayout{2 on 1}`) is
built without that imposition. The layout commands are disabled for the build.

**Non-cumulative overlays differ from the last slide.** In handout mode Beamer shows whatever is
visible on *some* slide: `\only<1>{A}\only<2>{B}` shows both A and B, and `\alt<1>{A}{B}` shows A.
reLaTeX does not warn about this yet. If it matters, add `handout:` specifications to choose what
the reader sees.

## Frames as sections

- Each frame with a title (`\frametitle{...}` or `\begin{frame}{...}`) opens a top-level section
  whose heading is the frame title.
- A frame without a title opens no section: its content continues the previous frame's.
- Beamer's `\section` and `\subsection` print nothing on a frame, so they are not headings in the
  export.
- The headline, footline, sidebars, background, logo and navigation symbols are page decoration,
  like a paper's running heads, and are left out.
- Blocks (`block`, `alertblock`, `exampleblock`) are kept as groups with their title and body.
  The coloured box is decoration.
- `columns` are read in source order, left column first, which is the order a narrow screen
  needs.
- A frame continued by `allowframebreaks` keeps its printed continuation titles. A title that
  interrupts an open list can appear as an aside inside it. Profiled Beamer title-page fields
  appear as front matter.
- Lists with overlay specifications (`\item<2->`) are ordinary lists. Beamer's item marker, the
  triangle, is kept.

## Not done yet

- Real final-state semantics for non-cumulative overlays (`\only<1>`, `\alt`, closed ranges like
  `<1-2>`), and a warning when a deck uses them.
- Columns as a responsive layout.
- Beamer's `\section` grouping the frames, as chapters group sections in a book.
- Numbers for untitled frames.
- Decks that need shell escape (`minted`) cannot be built. Supply packages that are absent from
  TeX Live with the source or through a local search path.

An unsupported PDF drawing can produce `figure.source_unsupported` ("Unbound native PDF literal
has no inspectable original graphic source"). Compare the frame in the export with the handout
to see whether a drawing is missing.
