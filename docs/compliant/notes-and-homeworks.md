[Walkthrough](walkthrough.md) · [Overview](README.md) · [Beamer Slides](slides.md) · **Notes & Homeworks** · [Books](books.md) · [Reference Manual](../guide/index.md)

# Quickstart: Notes, Syllabi, Homeworks & Exams

For single-document LaTeX files (`article`, `amsart`, `exam`, `scrartcl`, etc.).

> **Official UIUC guidance:** [Documents Guide](https://digitalaccessibility.illinois.edu/guides/documents) · [CITL Math Accessibility Guide](https://citl.illinois.edu/math-accessibility-guide).

## Run it

From the folder holding `hw04.tex`:

```sh
relatex hw04.tex --accessible
```
*(Sharing one folder with `hw04-solutions.tex` or other homeworks? Add `-o out-hw04` on both runs, open `out-hw04/html/accessibility.html`, and finish one file before converting the next. Do not pass `-o` to `relatex lint` or `relatex alt review`.)*

## Finish up

1. Open `html/accessibility.html` (or `out-hw04/html/accessibility.html`).
2. If items are open, run `relatex lint --accessibility . --main hw04.tex` and close them using [The 4 Author Tasks](author-tasks.md).
3. Re-run `relatex hw04.tex --accessible` (with `-o out-hw04` if used), then follow [Publishing](publishing.md).

## Four good habits for course templates

- **Use real headings** (`\section`, `\subsection`, or problem environments) instead of `\textbf{Problem 1.}` ([UIUC Headings](https://digitalaccessibility.illinois.edu/getting-started/accessibility-fundamentals/headings)).
- **Declare language once** in your template (`\documentclass[11pt,english]{article}`).
- **Avoid screenshots** of schedules or code—use `tabular` (with a rule under the header row) and `verbatim` or `listings`.
- **Keep `relatex/alt.toml`** beside your `.tex` files so next semester reuses your alt text automatically.

---
**Back:** [Step-by-Step Walkthrough](walkthrough.md) · **Full technical details:** [Converting reference](../guide/converting.md)
