# Your TeX search path (TEXINPUTS)

reLaTeX reads `TEXINPUTS` as `lualatex` does, so a paper builds with the same files as your own
build. With `TEXINPUTS=~/papers/styles//:.:../:../../:`, a newer `shared.sty` in
`~/papers/styles` wins over a stale copy beside the paper, for `relatex`, `rlx` and
`relatex synctex` alike:

- the directories are searched in your order; a relative entry (`.`, `../`) is read from the main
  file's directory, as `lualatex` run there reads it, and `//` searches below a directory;
- an empty entry (a leading, doubled or trailing colon) is TeX's own tree; without one, only your
  directories are searched, as kpathsea does;
- reLaTeX's own TeX files come just before TeX's tree;
- what your directories hold counts as a source: a changed shared style rebuilds, and `rlx` is no
  longer `up to date`;
- the run records the path as you wrote it (your home directory as `~`) in `run.json` and the
  output's `provenance.json` (`tex_search_path`), and `relatex --report` prints it on the terminal.

`--hermetic` builds without it: the paper's own files and TeX's tree only, as an archive is built.
ZIP inputs always build without the caller's search paths.

Local TeX builds also read `BIBINPUTS`. They use `BSTINPUTS` when `TEXINPUTS` or `BIBINPUTS`
is set. The Typst bibliography lookup can use `BSTINPUTS` on its own.
