# Why reLaTeX needs a paper that builds on LuaLaTeX

reLaTeX converts a LaTeX paper to HTML, EPUB, Markdown and Typst. It builds everything with
LuaLaTeX and needs a paper that **compiles on LuaLaTeX with no errors**. Most papers written for
pdfLaTeX or XeLaTeX build there unchanged, or with a small compatibility layer
([details](guide/engines.md)). A paper whose build reports an error is not supported. This page
explains why.

## LaTeX has no syntax tree

Most document converters read a file, build a tree (headings, paragraphs, formulas) and write
that tree in another format. LaTeX does not allow this. A `.tex` file is not a document; it
is a program written in TeX's macro language. `\section`, `\begin{theorem}` and `\cite` are
not data but macros that expand into other macros, which expand into more. What a paper means
(what is a heading, which number a theorem gets, what a citation points to) exists only after
all of that has been expanded, and usually only after several runs have settled the
cross-references.

TeX is also Turing complete. A paper can redefine any command, change how characters are read,
load packages that rewrite the internals of other packages, and compute text at typesetting
time. No parser that reads the source can know what the author's macros will do without
running them. The only faithful reader of a LaTeX paper is TeX itself.

## What reLaTeX does instead

reLaTeX does not parse your LaTeX. It runs LuaLaTeX on your sources and watches. It acts as a
parasite inside the typesetting run:

- reLaTeX loads its own LaTeX package (`tex/relatex.sty`) and Lua code (`tex/relatex*.lua`)
  into the build. They register callbacks and hooks that observe what TeX really builds:
  paragraphs and boxes as node lists, each glyph with its font and position, each formula as
  TeX's own math list, the counters, labels and references as they are resolved.
- While TeX builds the PDF, this code records the structure (headings, theorems, floats,
  citations, links, formulas) as events. A later stage reconciles the events from the
  builds into a document model, and the exporters write that model.
- The observers are meant to change nothing in TeX's output. reLaTeX builds the paper
  without them as well (the ordinary build) and the PDF of that build is the reference.
  Where the export and the PDF disagree, the PDF is right. The independent acceptance
  checks also take their expectations from what TeX did in the ordinary build (for
  example, `tex/relatex-oracle.lua` records every math list TeX builds), not from a second
  reader of your source.

So the PDF arbitrates fidelity. reLaTeX never guesses what a macro meant; it records what
TeX did with it.

## Why only LuaLaTeX

The callbacks that expose nodes, fonts and math lists to a running program exist in LuaTeX.
pdfTeX, XeTeX and classic TeX offer no equivalent, so reLaTeX has nothing to observe there.

Most papers written for another engine still build on LuaLaTeX, some of them through a small
compatibility layer that reLaTeX adds when the log calls for it ([pdfLaTeX and XeLaTeX
sources](guide/engines.md)). Some do not. The usual causes are input encodings other than
UTF-8 (the shim converts a single recognised legacy encoding, such as Latin-1), XeTeX-only
packages such as `xeCJK`, pdfTeX-only primitives the layer does not cover, and font setups that
differ between engines. For those the fix is in the paper. reLaTeX does not emulate the other
engines.

## Why an error is fatal

When TeX meets an error, it does not stop. It recovers: it drops tokens, inserts a brace,
skips material or treats an unknown command as nothing, and carries on. The PDF that results
is wrong in ways nobody specified, and the damage depends on TeX's recovery rules, not on
anything the author wrote or intended.

reLaTeX works by comparing what it records with the PDF. After an error the PDF is no
ground truth: there is nothing to say whether a missing formula or a shifted heading is
correct. The task, already hard, becomes close to impossible. reLaTeX therefore refuses
rather than guess, and reports the first TeX error with its file and line. The same goes for
a paper whose builds never settle (references or citations still undefined after the last
pass), since the numbers in the PDF are not final.

## What you can do

1. Build the paper with `lualatex` (with `bibtex` or `biber` as the paper needs) until the
   build has no errors.
2. Run it enough times that no reference or citation is undefined.
3. Run `relatex`.

If the paper only builds with another engine and the compatibility layer is not enough, make it
build on LuaLaTeX first (see the list of what still fails in
[pdfLaTeX and XeLaTeX sources](guide/engines.md#what-still-does-not-work)).
`relatex doctor` shows which programs reLaTeX found, and [troubleshooting](guide/troubleshooting.md)
lists the messages you may see.
