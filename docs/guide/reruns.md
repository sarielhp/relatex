# Caching, attempts and reruns

reLaTeX keeps its work outside your paper, in a project cache under `~/.cache/relatex/p/<8-hex>/`
(the layout is in [How it works](how-it-works.md#the-project-cache)).
`$XDG_CACHE_HOME` replaces `~/.cache` when set. A rerun reuses every step whose inputs did not change,
so converting an unchanged paper again, or with other formats, rebuilds nothing in TeX. The two newest attempts are kept;
older ones are removed, and the kept ones are compressed with zstd when it is installed.

| Option | Effect |
|---|---|
| `--no-cache` | run every step afresh, write no cache |
| `--force STAGES` | rerun these steps and everything after them, for example `--force export`. Steps: `input`, `engine`, `reconcile`, `layout`, `synchronize`, `export`, `publish`; or one format, such as `export.html` |
| `--resume ATTEMPT` | continue from an earlier attempt directory, with its settings |
| `relatex replay ATTEMPT [--force STAGES]` | the same as `--resume ATTEMPT` |
| `--work DIR` | put the attempt in DIR (inside the output directory or the project cache) |
| `--product DIR` | write the full product to DIR instead of the project cache, and no output directory unless `-o` is given |
| `--jobs N` | parallel LaTeX builds, 1 to 8 (default 2) |
| `--no-layout` | skip the page graphics; also turns off source synchronization |
| `--no-sync` | skip the word-to-source map |

The setting `"work": "output"` keeps attempts in `_work/`, the stage cache in `_cache/stages/`, and
the full product in `_product/` of an output directory selected with `-o`. When output goes to the
paper's own directory, reLaTeX uses the project cache.

## When a conversion fails

After a failed conversion, reLaTeX tries to move earlier results such as `accessibility.json`,
`accessibility.html` and the pages into `_stale/`. It uses the product and the project cache's record
of the output directory. The error names the record when the move succeeds and
`_conversion-failed.txt` there says what failed. The next successful conversion clears them.

What the error message and the evidence directory hold, and what to do about the common causes:
[Troubleshooting](troubleshooting.md).
