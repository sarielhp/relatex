[Walkthrough](walkthrough.md) · [Overview](README.md) · **Author Tasks** · [Publishing](publishing.md) · [Outside Scope](outside-relatex.md) · [Reference Manual](../guide/index.md)

# The 4 Most Common Things Only You Can Supply

`relatex` handles headings, MathML, reading order, links, landmarks, text/rule contrast repair, and packaging automatically. Four common items block accessibility claims because they depend on author intent—see **Items in your source** in `html/accessibility.html` or run `relatex lint --accessibility .` (adding `--main FILE.tex` if your folder has multiple `.tex` files), then open only the cards you need:

1. [**Document language**](language.md) — 1 option in `\documentclass` so screen readers pronounce prose and math properly.
2. [**Figure descriptions (alt text)**](alt-text.md) — short plain-English text for each informative figure (or marking decorative logos).
3. [**Table headers**](tables.md) — putting a rule under the header row (or declaring unusual header layouts).
4. [**Colour-only captions**](colour.md) — pairing colour with a non-colour cue and attesting in one line.

*(Lint can also report bare links, bold-only pseudo-headings, complex figures, or ambiguous math operators—each comes with its own `fix:` line.)*

After closing the listed items, re-run `relatex FILE.tex --accessible` and check `html/accessibility.html`.

---
**Previous:** [Step-by-Step Walkthrough](walkthrough.md) · **Next:** [1. Document Language](language.md) · **Detailed options:** [Accessibility reference](../guide/accessibility.md)
