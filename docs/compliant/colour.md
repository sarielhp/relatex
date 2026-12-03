[Walkthrough](walkthrough.md) · [Author Tasks](author-tasks.md) · [1. Language](language.md) · [2. Alt Text](alt-text.md) · [3. Tables](tables.md) · **4. Colour**

# 4. Handle Colour-Only Captions

Accessibility standards generally prohibit relying on colour alone ("the red curve", "highlighted in blue"). For official guidance, see [UIUC: Color & Contrast](https://digitalaccessibility.illinois.edu/getting-started/accessibility-fundamentals/use-color). `relatex` flags any caption that names a colour so you can verify a non-colour cue exists.

## Step 1: Pair colour with a non-colour cue and reconvert

Distinguish curves or regions using line styles (solid vs. dashed), markers (circles vs. triangles), patterns, or direct labels, mention that cue in the caption, and **re-run `relatex FILE.tex --accessible`** so the exported caption updates:

- *Before:* "Shortest path (red) versus greedy path (blue)."
- *After:* "Shortest path (solid red) versus greedy path (dashed blue)."

## Step 2: Paste the attestation line

After reconverting, run `relatex lint --accessibility .` (or check `html/accessibility.html`). It prints the exact one-line comment with the caption's SHA-256 hash—paste it into your `.tex` file (note the British spelling `colour_captions` and quotes around the hash):

```latex
%% relatex colour_captions: fig:paths = "e3d76d2156f..."
```

*(Prefer keeping attestations in `relatex/hints.json` instead of a TeX comment? `relatex lint` also prints the JSON form; see the [Accessibility reference](../guide/accessibility.md).)*

If you later edit the caption text, its hash changes and `relatex` automatically reopens the check so an attestation cannot go stale.

## Step 3: Reconvert once more

Run `relatex FILE.tex --accessible` and confirm `use_of_color` is closed in `html/accessibility.html`.

---
**Previous:** [3. Table Headers](tables.md) · **Next:** [Publishing Outputs](publishing.md)
