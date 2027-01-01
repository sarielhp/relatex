# Accessibility items and their fixes

Items of `relatex lint --accessibility` (`kind` in `--json`), each at its file and line:

| Kind | Meaning | Example fix |
|---|---|---|
| `language` | no declared document language. The export uses the language it recognises with certainty (`language.detected`) or falls back to English (`language.undeclared`) | `\documentclass[english,12pt]{memoir}`; polyglossia: `\setdefaultlanguage{english}`. One line, usually in a shared prefix |
| `table` | a data table without recognised headers. reLaTeX can infer data table headers. Layout tables need none | `\midrule` under the header row and none between the body rows, or a longtable head, or the hint below |
| `caption` | a missing or uninformative caption | `\caption{Running time against n for both algorithms}` |
| `colour` | a figure or table caption names colours ("the red line"); colour alone may carry the meaning (WCAG 1.4.1) | say it with a word or pattern: "the dashed line (Algorithm B)". Remove the colour words or attest the caption as described below |
| `link` | link text that names nothing ("here", a bare URL) | `\href{https://example.org/notes}{the lecture notes}` |
| `figure`, `drawing` | a graphic or TikZ drawing without a description | `\includegraphics[alt={…}]{f}`, or an entry in `relatex/alt.toml` |
| `draft` | a description is a model draft nobody reviewed | read it, then `relatex alt accept NAME` |
| `long` | a complex figure (a plot, a rich diagram) with only a short description (advice) | `relatex alt set NAME --long "…"` |
| `heading` | a paragraph that is only bold text looks like a heading (advice) | `\paragraph{…}` or `\subsection{…}` |
| `math` (`--math`) | bars that no macro gives a meaning (advice) | one macro per meaning: `\abs{x}`, `\card{S}`, `\norm{v}`; never a list per formula |
| `hint` (`--math`) | a speech hint for a macro that the paper neither defines nor uses | correct the macro's name, without its backslash, or remove the hint |

**Table header hints.** Where the table's rules are not what you mean, say so once in a comment, keyed
by the table's `\label` or the number its caption prints:

```latex
%% relatex tables: tab:results = "header_rows=1 header_columns=1"
```

Either field may be left out (that direction is then read from the typesetting; `0` says the table has
none). A plain key names a table float; a table inside a figure float (or one of several tables in a float) is
named by the float's label or number and the table's position in it, counted from 1: `%% relatex tables: fig:wspd#1 = "header_rows=1"`
(the lint gives the exact line). The hint says only what you write.

**Colour caption attestation.** A caption that names a colour is open for `use_of_color` even when the figure also
says it by line styles or markers; reLaTeX cannot see that, you can. Attest the caption as it stands in
`relatex/hints.json`, keyed by the float's `\label` (else its number) with the sha256 of the caption text, which the lint
prints with the exact line:

```json
{"colour_captions": {"fig:wspd": "29bce34e22fed06e947593104bf0a78f257375733c64750c44e2ac7f4b9b0d99"}}
```

The caption is then listed as attested (in `accessibility.json` and `accessibility.html`), not as a gap. Editing
the caption voids it. reLaTeX never attests for you, and it does not verify the figure.

## The language patch and the marked copy

**The language patch uses an existing declaration first.** It looks for `\DocumentMetadata`,
then babel or polyglossia without a language. Otherwise it adds a class option such as
`\documentclass[english,…]{memoir}`. Adding babel can redefine a command such as `\frq`. For example, it can replace
`\newcommand{\frq}{f}` with a command that prints `›`. Adding `\DocumentMetadata{lang=en}` can enable
tagging code that conflicts with a package such as `enumitem`. A class option defines no commands, and babel can pick it up if loaded.

**The marked copy** (`--annotate DIR`): each item is a comment line `%% relatex-a11y: KIND N — what is
missing. Fix: …` before the spot (`N` is the number in `REVIEW.md`), the note's line is written commented
out where it goes (uncomment it), and a figure without a description gets
`alt={TODO: describe figs/voronoi.pdf}`, or `alt={DRAFT: …}` holding an unreviewed draft: check it and
delete `DRAFT:`. Comments and `alt` keys change nothing on the page. Rebuild and run the lint on the
copy: a placeholder still reading `TODO:` or `DRAFT:` is listed again. A drawing named only by the last
conversion (`figs/figure-2`) has no source line and is in `REVIEW.md` alone. `DIR` must be new, empty or
an earlier review copy; the paper directory, a directory holding it and any other non-empty directory
are refused.
