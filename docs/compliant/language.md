[Walkthrough](walkthrough.md) · **1. Language** · [2. Alt Text](alt-text.md) · [3. Tables](tables.md) · [4. Colour](colour.md)

# 1. Declare Document Language

Screen readers rely on the document's declared language to pronounce words and math properly (see [UIUC: WCAG Principles](https://digitalaccessibility.illinois.edu/resources/wcag-principles-and-guidelines)).

## What to do

Add your language to the options inside `\documentclass[...]` at the top of your main `.tex` file (comma-separated if you already have options like `11pt` or `aspectratio=169`):

```latex
\documentclass[11pt,english]{article}
```

*(Keep your actual class—`beamer`, `book`, `report`, `exam`, etc.—and substitute your language if not English. `\usepackage[english]{babel}` or polyglossia's `\setdefaultlanguage{english}` also work.)*

Then re-run `relatex FILE.tex --accessible`.

---
**Back:** [the four author tasks](scope.md#the-four-things-only-you-can-supply) · **Next:** [2. Figure Alt Text](alt-text.md)
