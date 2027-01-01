# 2. Add Figure Descriptions (Alt Text)

[All pages for instructors](README.md)

Every informative figure needs a short plain-English description of what a listener would miss from the caption alone. Write spoken words (for example *"O of n log n"*), not raw LaTeX (`$O(n \log n)$`). See [UIUC: Alternative Text for Images](https://digitalaccessibility.illinois.edu/getting-started/accessibility-fundamentals/alternative-text-images).

## Step 1: See every missing figure and its exact name

After running `relatex FILE.tex --accessible` at least once, run:

```sh
relatex alt review .
```

This prints every missing figure key (never pass `-o out-...` here). To view each figure rendered beside its caption and PDF crop, run `relatex lint --accessibility . --review-page review/` and open `review/index.html`. *(Note: `html/accessibility.html` counts figure placements, while `relatex lint` groups repeat uses—one description covers every placement of that graphic.)*

## Step 2: Add descriptions (pick whichever style you prefer)

**Option A — One sidecar file (leaves your `.tex` untouched):**
Create a `relatex/` folder (`mkdir -p relatex`) and create `relatex/alt.toml` using the exact keys printed by `relatex alt review .` (never include folder prefixes like `figs/`; quote keys containing a dot, e.g. `[figs."plot.1"]`):

```toml
[figs.tree-example]
alt = "Binary search tree with root 8, left subtree 3 (children 1 and 6), and right subtree 10 (right child 14)."
```
*(For a complex chart, add a `long = "..."` line below `alt`. TikZ drawings also get generated keys such as `fig-1` in `relatex alt review .`.)*

**Option B — Directly in your LaTeX:**
```latex
\includegraphics[width=0.7\linewidth, alt={Binary search tree with root 8...}]{tree-example.pdf}
\begin{tikzpicture}[alt={Directed graph with three vertices A, B, C...}]
```

## A figure made of many pictures

A comparison of dozens of small pictures needs one description, not dozens. Describe one of them and add `covers = "figure"`; a
screen reader then reads that text once and skips the other pictures
([one description for many pictures](../guide/alt-review.md#one-description-for-a-figure-of-many-pictures)):

```toml
[figs.result-01]
alt = "Five inputs in rows, six methods in columns; only the last method keeps the thin lines."
covers = "figure"
```

If your pictures go through a macro of your own that already takes a description, tell reLaTeX which argument it is:
[`description_macros`](../guide/configuration.md#description_macros).

## Purely decorative logos or ornaments

Mark decorative graphics so screen readers skip them—either in LaTeX (`\includegraphics[artifact]{university-logo.pdf}`) or in `relatex/alt.toml` (`decorative = true` under `[figs.university-logo]`).

Then re-run `relatex FILE.tex --accessible`. *(Want a vision model to draft starting descriptions for many figures? See the [Figure descriptions reference](../guide/figure-descriptions.md).)*

---
**Previous:** [1. Language](language.md) · **Next:** [3. Table Headers](tables.md)
