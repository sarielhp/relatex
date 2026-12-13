[Walkthrough](walkthrough.md) · [Start](README.md) · [Beamer Slides](slides.md) · **Notes & Homeworks** · [Books](books.md) · [Reference Manual](../guide/index.md)

# Quickstart: Notes, Syllabi, Homeworks & Exams

For single-document files (`article`, `amsart`, `exam`, `scrartcl` and so on). Official guidance: [Documents Guide](https://digitalaccessibility.illinois.edu/guides/documents).

## Run it

From the folder holding `hw04.tex`:

```sh
relatex hw04.tex --accessible
```

Several files in one folder (for example `hw04-solutions.tex`): see [several files in one folder](walkthrough.md#several-files-in-one-folder).

## What to check

Open `html/accessibility.html`. Problems are headings written as `\textbf{Problem 1.}`, missing language, tables without a header rule, and figures without descriptions.

## What to fix

Close the open items with the [four author tasks](scope.md#the-four-things-only-you-can-supply). To avoid them next term, see [habits for course templates](template-habits.md). Details: [converting reference](../guide/converting.md).

**Done when** the report lists no open items; then [publish](publishing.md).
