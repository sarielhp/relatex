# Descriptions in your LaTeX

reLaTeX reads graphic keys and description macros already in your LaTeX. Direct graphic keys
come first. See [Precedence](#precedence) below for `\Description`, `\relatexalt` and the sidecar.

```latex
\includegraphics[width=.6\linewidth, alt={A circle of radius r centred at p}]{disk}
\includegraphics[actualtext={∑}]{sum-sign}      % an image that is text: its text
\includegraphics[artifact]{ornament}            % decoration: screen readers skip it
\includegraphics[alt={}]{rule}                  % the same: an empty alternative

\begin{figure}                                  % acmart
  \includegraphics{voronoi}
  \Description[Voronoi diagram of seven points]{The Voronoi diagram of seven points in the
    plane. Each point lies in its own convex cell; the three cells around the shaded vertex v
    meet there, and v is equidistant from their three points.}
  \caption{…}
\end{figure}
```

- **`alt={…}`** is the figure's text alternative (graphicx and the kernel accept the key since
  2024; older LaTeX ignores it). Formatting commands in it are dropped (`\emph{x}` reads `x`).
- **`actualtext={…}`** is for an image that *is* text (a symbol, a logo spelling a word): it is
  read as that text.
- **`artifact`** or **`alt={}`** marks decoration (a rule, an ornament, a logo repeated on every
  page): the page writes `alt="" role="presentation"`, screen readers skip it, and the
  accessibility report counts it as decorative, not as missing.
- **`\Description[short]{long}`** (acmart) describes every included graphic of its figure (a figure drawn with TikZ
  still needs an entry in `relatex/alt.toml`), wherever in the
  figure it stands. The short form is the alternative and the long one the *long description*;
  without a short form, a text up to 150 characters is the alternative alone, and a longer one
  becomes the long description. Its first sentence becomes the alternative, shortened if needed. An `alt` key on a
  graphic wins over its figure's `\Description`.
- **`\relatexalt{alt}{short}[details]`** is reLaTeX's own: the alternative, the short description
  (about 40 words, `{}` for none) and optionally the details, the three texts of an entry in
  `relatex/alt.toml`, written in the figure. It describes every included graphic and every TikZ
  drawing of its figure, in any document class, and wins over the figure's `\Description`; an `alt`
  key on a graphic or a tikzpicture still wins over it. Put the no-op definition in your preamble so
  the paper compiles unchanged without reLaTeX (reLaTeX replaces it with its own):

  ```latex
  \ProvideDocumentCommand\relatexalt{m m o}{}   % LaTeX 2020-10 or later
  ...
  \begin{figure}
    \includegraphics{voronoi}
    \relatexalt{Voronoi diagram of seven points}
      {Each point lies in its own convex cell; three cells meet at the shaded vertex v.}
      [v is equidistant from the three points whose cells meet there, so it is the centre of the
       circle through them, and that circle holds no other point.]
    \caption{…}
  \end{figure}
  ```

  Unlike the other forms, it yields to your file: an entry of yours or a reviewed one in
  `relatex/alt.toml` for the figure replaces it (a model draft does not, and `relatex alt draft`
  skips the figure), so a text you correct on the review page wins over the copy in the source.
  The details may start on the next line; a blank line before `[` ends the macro.
- **`\DocumentMetadata{lang=de}`** declares the document's language when babel or polyglossia
  does not (see [Accessibility](accessibility.md)).

**Long descriptions.** A complex figure (a plot, a diagram) needs more than one sentence. Its
long description follows the figure's paragraph on the page as a disclosure, "Description of the
figure", that any reader can open; the image names it with `aria-details` and its text with
`aria-describedby`, so a screen reader reads the alternative and then offers the long text.
Markdown and Typst print it after the figure; a tagged PDF attaches it to the Figure as an
associated text file, its `/Alt` staying the short text. In the descriptions file, an entry's
`long = "…"` does the same (`relatex alt set NAME --long "…"` writes it): keep it to about 40
words. `relatex lint --accessibility` notes figures of the last conversion that look complex (many
text labels and drawn marks) and have a short description only.

**Details.** Only when a reader following the text needs more than that (a construction a proof
walks through, a table-like or step-by-step figure), an entry's `details = "…"` (up to about 150
words) adds a second disclosure, "More about this figure", inside the first one after the long
description. Only the page and the EPUB show details; Markdown, Typst and the tagged PDF leave them
out (the PDF has room for one alternative and one description). Details extend the long description:
an entry with `details` also has `long`.

Graphic keys and `\Description` are recorded as `source`. `\relatexalt` is recorded as
`source_macro`. `relatex alt draft` skips figures already described in the source, and
`relatex alt review` shows them as done. An author or reviewed sidecar entry can override `source_macro`.

## Precedence

The collector uses direct graphic keys first, then `\relatexalt`, then an enclosing
`\Description` for an included graphic. A description from a direct key or `\Description`
takes precedence over the file. For `\relatexalt` it is the other way round: an author or reviewed entry in the file
overrides it, but a sampled entry or an open draft does not.

## The descriptions file

`relatex/alt.toml` lives in the paper directory, the one you convert. reLaTeX reads it on every
conversion and never changes your LaTeX. It is a [TOML](https://toml.io) file with one table per
figure:

```toml
[figs.disk]
alt = "A circle of radius r centred at the point p, with p marked by a dot."

[figs.voronoi-3]
alt = """
The Voronoi diagram of seven points in the plane: each point lies in its own convex cell,
and the three cells around the shaded vertex v meet there."""
```

**The figure's name** (`disk`, `voronoi-3`) is the name of its file in the export's `figs/`
directory, usually without the extension. `html/figs/disk.svg` is `[figs.disk]`. When two distinct displayed figures
share a stem, the keys keep their extensions, for example `[figs."plot.svg"]` and
`[figs."plot.png"]`. A displayed SVG and its companion source PDF use one entry. For example, a paper can include `9318fig1.eps`, which reLaTeX converts to `9318fig1-eps-converted-to.pdf`. When the displayed file is `html/figs/9318fig1-eps.svg`, its key is `[figs.9318fig1-eps]`, also when `9318fig1-eps.pdf` is beside it. reLaTeX names figures
after the file you included (`\includegraphics{figures/disk}` gives `disk`), and numbers
figures it drew itself (`fig-1`, `fig-2`, …). A name with a dot in it is written in quotes:
`[figs."plot.v2"]`. `relatex alt review` lists every name, so you never have to guess.

The keys of an entry (`alt`, `long`, `details`, `decorative`, `covers`, `view`, `provenance`, `sha256` and the drafting history) are in
[Reference](alt-reference.md#entry-keys); for `covers` see [One description for a figure of many pictures](alt-review.md#one-description-for-a-figure-of-many-pictures).

Write entries by hand whenever you like: without `provenance` they are yours. Drafting keeps existing author, reviewed and sampled entries. It edits the file line by line, so
comments (`# …`) and entry order stay as you left them.

A mistake in the file (an unknown key, an unclosed string) is reported with its line number, and
the conversion goes on without the file's descriptions (`alt.invalid`).

A ZIP can include `relatex/alt.toml` beside the selected main file. Editing commands take a paper
directory. For directory inputs, the sidecar is left out of the snapshot. Changing it alone lets
the next conversion reuse the cached TeX build and write the outputs again.
