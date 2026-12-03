[Walkthrough](walkthrough.md) · [Author Tasks](author-tasks.md) · [1. Language](language.md) · [2. Alt Text](alt-text.md) · **3. Tables** · [4. Colour](colour.md)

# 3. Mark Table Headers

Screen readers announce column and row headers as students move cell by cell. For official table-design guidance, see [UIUC: Tables](https://digitalaccessibility.illinois.edu/getting-started/accessibility-fundamentals/tables).

`relatex` infers headers automatically whenever a clear horizontal rule separates the header row from the data. Both fixes below apply to **HTML, EPUB, and the tagged PDF** automatically—you do **not** need `\DocumentMetadata{tagging=on}`.

## Fix A (simplest): Put a rule directly below the header row

```latex
\begin{tabular}{lcc}
\toprule
Algorithm & Time & Space \\
\midrule
Mergesort & $O(n \log n)$ & $O(n)$ \\
Heapsort  & $O(n \log n)$ & $O(1)$ \\
\bottomrule
\end{tabular}
```
*(`\midrule` requires `\usepackage{booktabs}`; `\hline` works with no extra package.)*

## Fix B: Multi-row headers or row headers in column 1

Place a one-line comment in your `.tex` file (for example right above the table), naming the table's `\label`:

```latex
%% relatex tables: tab:runtimes = "header_rows=1 header_columns=1"
```
*(Use `header_rows=0 header_columns=1` for a row-header-only table; `header_rows=0 header_columns=0` leaves the table without headers and does not close `table_headers`.)*

Then re-run `relatex FILE.tex --accessible`.

---
**Previous:** [2. Alt Text](alt-text.md) · **Next:** [4. Colour Captions](colour.md)
