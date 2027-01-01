# The build stopped: common causes and source problems

For what a failed conversion prints and where its evidence is, see [Troubleshooting](troubleshooting.md#when-a-conversion-fails).

## The build stopped: common causes

**"LuaLaTeX failed on the paper: …".** A real TeX error, with the file and line. Fix it as you
would in your own build. If your source builds with pdfLaTeX or XeLaTeX but not here, see
[pdfLaTeX and XeLaTeX sources](engines.md).

**"The builds did not converge".** The final log still requested a rerun that reLaTeX could not
treat as settled. The message can name unresolved uses (`reference sec:two, citation knuth84 and
3 more`) or say LaTeX still asked for another run. A stable build can export printed `??` or `[?]`
with a diagnostic. Check the last `pass-N.log` in `control/output/` for `LaTeX Warning:
Reference … undefined` and `Citation … undefined`. Look in `bibtex-1.log` or the Biber logs for
missing entries. The usual causes include:

- a `\ref` to a label that does not exist (a typo, or a label in a file that is not included);
- a bibliography database outside the paths the build searches (below);
- a `.bib` entry missing, or a BibTeX error.

**Bibliography outside the source.** A local build can use `BIBINPUTS`. Copy the `.bib` file into
the paper directory for a self-contained build. You can also supply `NAME.bbl` beside the main file,
as arXiv does. reLaTeX uses the supplied file when TeX can read it. If biblatex rejects its format,
the build can still need Biber or BibTeX and the databases.

**"Cannot tell which file is the main one".** Several `.tex` files could be the main file. Use
`--main FILE` or `main.ignore` ([Converting a paper](converting.md#what-relatex-reads)). Before it
asks, reLaTeX narrows several documents by three rules, in this order, and takes the file that
remains alone: the one top-level file of arXiv's own `00README.json` (or `00README.XXX`); drop candidates
that another candidate `\input`s or `\include`s; prefer candidates in the paper's root directory.
The choice is recorded as `selection` in the input inventory (`layers/01-input/input/inventory.json`). Supply `--main FILE` if the paper
and a separate supplement both remain candidates.

**"No .tex file … begins a document".** No `.tex` file has `\begin{document}` outside a comment;
check the directory, or name the file with `--main`.

**"Selected TeX installation lacks makeindex" (or bibtex, biber).** The TeX Live reLaTeX uses
lacks the program, or it is not beside `lualatex`. See
[Configuration](configuration.md#environment-variables).

**"Missing bubblewrap for untrusted paper compilation"** or **"TeX sandbox is unavailable".**
Install bubblewrap (`bwrap`); it must be able to create its sandbox as your user (the sandbox check's log is named in the message).

**Skipped links and special files.** A directory snapshot follows links to regular files inside
the paper. It reports and skips dangling links, links to directories or outside files, and special
files. Copy required files into the paper. ZIP entries cannot be symbolic links or special files.

**"html exists in DIR and reLaTeX did not write it".** An entry reLaTeX is about to write (`html/`, `markdown/`,
`typst/`, `NAME.epub`, ...) exists in the output directory and an earlier conversion did not write it, so it is yours.
Nothing was deleted. Move it away, or write elsewhere with `-o DIR`.

**"Bundle exceeds expanded byte limit".** The document bundle exceeded its 1 GiB expanded size limit.

## Source problems to check

These are common source and build problems. Some stop conversion. Others leave a PDF with
missing or unresolved content. Check the engine log and fix the source before distributing it.

| Reason | What it means | What to do |
|---|---|---|
| Build error | LuaLaTeX could not build the paper, even with the compatibility layer | read the log; see [engines](engines.md) |
| Missing dependency | a package, class or style file is not in TeX Live or the paper (`File 'x.sty' not found`, a missing `.bst`) | install it with `tlmgr`, or put the file in the paper directory |
| Missing asset | a figure or `.bib` file the paper names is missing | add the file |
| Time limit | a build command timed out | find the stalled command in the attempt logs |
| Bibliography error | BibTeX or Biber failed | read `bibtex-1.log` or the Biber log |
| Repeated bibliography runs | the bibliography request changes during the build | compare the bibliography requests and logs from successive passes |
| Unreadable PDF | the build produced no readable PDF with pages | — |
| Missing glyphs | the log has `Missing character: There is no … in font …`: characters were silently left out of the PDF | use a font that has those characters, or a package that provides them |
| Unbalanced input | the log ends with `(\end occurred inside a group at level N)` or `(\end occurred when \ifx on line N was incomplete)`: a `{` or `\begingroup` never closed, or a missing `\fi`. TeX finishes anyway, but everything after that point is set inside the group | find the unclosed group or conditional (often a `\endinput` inside an `\if…\fi` guard) |
| Missing include | the log has `No file NAME.tex.` from an `\include`: a whole chapter is silently absent | fix the file name or add the file |
| Unresolved references | undefined references or citations after the last pass | as above |
| Unsettled build | reference files keep changing or a new rerun request remains after the pass limit | look for labels or page references that change with each pass |
| DVI-only graphics | figures meant for a DVI driver (`graphicx[dvips]`, `\special{psfile=…}`), which a PDF build drops | use `\includegraphics` without a driver option |
| Untyped front matter | the class has no role profile, or the title block did not record a role for the printed text | use the class's title and author commands, such as `\author`, `\icmlauthor`, or spconf's `\name` or `\twoauthors`, and its title-making command |

A build can finish despite missing glyphs, unclosed groups or a missing `\include`. Search your
LaTeX log for `Missing character`, `\end occurred` and `No file`. Front matter is typed from the
roles recorded for its class. An unprofiled class leaves that material untyped and reports
`frontmatter.unsupported`.
