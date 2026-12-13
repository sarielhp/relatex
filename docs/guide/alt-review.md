# Drafting, reviewing and accepting

## The short version

```sh
cd ~/papers/sums
relatex                          # convert once: relatex needs the figures
relatex alt draft --allow-upload # draft a description per figure (asks your approval the first time)
relatex alt review               # writes alt-review.html here: open it in a browser
$EDITOR relatex/alt.toml         # correct what the drafts got wrong
relatex alt accept --all         # the drafts you have read become your text
relatex                          # convert again: the outputs carry the descriptions
```

You can also skip the model entirely and write the file yourself; see [the descriptions file](alt-in-latex.md#the-descriptions-file).

The directory is positional for `draft`, `review`, `accept`, `set` and `import` (`--paper DIR` also works for the last three). `relatex lint --accessibility` lists every figure still without a description or with an unreviewed draft, and the walk-through that puts this step in its place (convert, lint, describe, reconvert, read the claims) is [Accessibility](accessibility.md). Decoration needs no description, and neither does a proof's QED mark drawn as an image: it is named "End of proof" automatically.

## Drafting

```sh
relatex alt draft [DIRECTORY] [--output DIR] [--limit N] [--redraft] [--allow-upload]
```

`relatex alt draft` reads the figures of the **last conversion** (from the product's `document.json.gz` in the project cache,
or the full product directory supplied with `--output DIR`), so convert first, and again after you change a
figure. For each figure, in reading order:

- an author, reviewed or sampled entry is **kept**. If the recorded figure identity changed,
  the entry is also listed as **stale**.
- a draft for the same figure identity is **cached**. The identity uses the source file's SHA-256.
  For applicable PDF views it also includes the selected page and box.
- an entry with the same identity under another name is **reused**:
  that text is copied, as a draft for you to review again, without sending the figure;
- otherwise the figure is sent and the answer is saved as a draft (`provenance = "model"`).

The file is saved after every figure, so stopping the command (Ctrl-C) keeps what it drafted.
`--limit N` sends at most N figures in one run (the rest are listed as waiting); `--redraft`
attempts to replace current drafts, for example after you change the command or model. A failed
attempt keeps the existing draft. Source, author, reviewed and sampled entries are skipped.
It prints each figure as it goes, then a report:

```json
{ "status": "success", "drafted": ["disk", "voronoi-3"], "cached": [], "kept": ["fig-1"],
  "stale": [], "waiting": [], "failed": [] }
```

## Reviewing and accepting

```sh
relatex alt review [DIRECTORY] [--output DIR]
```

writes `alt-review.html` in the configured output directory, which defaults to the current
directory. The command's `--output DIR` selects the full product to read. Open the page in a
browser. It works offline and
shows, for every figure:

- the picture, its caption and the paragraphs that cite it;
- its description and its state: **draft, not reviewed**; **reviewed**; **your text**;
  **no description**; or **written for an earlier version of the figure**;
- its long description and details, and for a figure that looks complex without a long one, a
  suggestion;
- what to do next, with the exact command;
- the description, the long description and the details in **editable fields**, with an **Accept** checkbox
  (not for a figure your LaTeX describes, which no entry overrides, nor one marked decorative).

### Reviewing in bulk on the page

Read each draft against its figure. Where it is right, tick *Accept*; where it is wrong, correct
it in the field (editing ticks *Accept* for you); for a figure without a description, write one.
*Tick every draft* ticks all the drafts at once, for when you have read them all. Then press
*Save the review file*: the browser saves `alt-review.toml` (in your downloads folder; keep it as `relatex/alt-review.toml`)
with the figures you ticked, and you take it back in the paper directory:

```sh
relatex alt import ~/Downloads/alt-review.toml
relatex alt import --paper ~/papers/sums ~/Downloads/alt-review.toml
```

- a draft you accepted **as shown** becomes `provenance = "reviewed"`, with the date;
- a text you **edited or wrote** becomes yours, `provenance = "author"` (the draft's model and date
  stay in the entry as its history);
- a figure you did **not tick** is left as it is: a draft stays a draft;
- a decision is **refused** when the figure's text in `relatex/alt.toml` changed after the page was
  written (a new draft, your own edit), when the entry describes another version of the figure, or
  when the text is empty; the command lists each refusal with its reason. Review those again.

The saved file records, for each ticked figure, the text the page showed beside your text, so
reLaTeX can tell an accepted draft from an edited one and never marks a text you did not see as
reviewed. It is not a `relatex/alt.toml` (it begins with a `[review]` table): saved over the
descriptions file by mistake, it is refused (`alt.invalid`) rather than taken for your descriptions.
The page's script only builds that file; with scripts off the page still shows everything, and the
commands below do the same work.

### Reviewing in the file

To write a text without opening the file, `relatex alt set NAME [DIRECTORY] --alt "…"`, `--long "…"` or
`--details "…"` (`--paper DIRECTORY`; `--long ""` or `--details ""` removes it) changes that line of the entry
and keeps the rest; a draft stays a draft until you accept it.

Read each draft against the figure. Correct the `alt` text in `relatex/alt.toml` where it is
wrong, then accept it:

```sh
relatex alt accept disk voronoi-3        # these figures
relatex alt accept --all                 # every draft in the file
relatex alt accept --all ~/papers/sums   # the directory is positional, as for draft and review
relatex alt accept --paper ~/papers/sums disk
```

Accepting changes `provenance = "model"` to `provenance = "reviewed"` and records the date; the
text is now yours and reLaTeX never replaces it. Editing a draft's text does not accept it:
the entry stays a draft until you run `accept`. Deleting an entry (or just its `alt`) makes the
figure undescribed again, and the next `relatex alt draft` drafts it afresh.

`relatex alt review` writes a separate review file. Run that command again after a conversion
when you want a fresh list.

**Why a saved file and a command?** A page opened from disk cannot write into your paper
directory without a server or a browser extension. Saving a file and importing it works in every
browser, offline, and keeps `relatex/alt.toml` a plain text file with a reviewable history in
version control.

## What the export and the report show

On the next conversion every described figure carries its text:

| Output | Where |
|---|---|
| Page and EPUB | `<img alt="…">` for image files and `aria-label` on informative inline SVG. A long description as `<details>` after the figure's paragraph, named by `aria-details` and its text by `aria-describedby` (EPUB metadata `longDescription`), with the details as a nested `<details>`, "More about this figure"; decoration as `alt="" role="presentation"` on an image |
| Markdown | `![…](figs/disk.svg)` (`![](…)` for decoration); a long description as a paragraph after it |
| Typst | `#image("…", alt: "…")`; a long description as a block after the figure |
| Tagged PDF | the Figure's `/Alt`; a long description as its associated file (`text/plain`, "Long description") |
| JSON / bundle | the image span's `alt`, `long_description`, `description_details` or `decorative`, and `alt_provenance` (`source`, `source_macro` for `\relatexalt`, `author`, `model`, `reviewed` or `sampled`) |

The collector uses direct graphic keys first, then `\relatexalt`, then an enclosing
`\Description` for an included graphic. A description from a direct key or `\Description`
takes precedence over the file. An author or reviewed entry can override `\relatexalt`.
Sampled entries and open drafts leave `\relatexalt` in place.

**Unreviewed drafts are used but stay marked.** A draft gives the figure text and counts separately. The conversion warns:

```text
paper: warning[alt.unreviewed]: 3 figure descriptions are model drafts nobody has reviewed (disk, …)
```

and with `--verify-browser` the accessibility report (`accessibility.json` in the product) has a row for
them, separate from figures with no text at all:

| Check | WCAG | Passes when |
|---|---|---|
| `image_alternatives` | 1.1.1 | every image has a text alternative (drafts count) |
| `image_drafts_reviewed` | 1.1.1 | no alternative is an unreviewed model draft |

Open model drafts block the claim. Drafts closed by sampled acceptance are marked `sampled` in
the report. AI reviewed those drafts and the author checked a sample.

**When a figure changes** after its description was written (its identity no longer matches `sha256`),
the conversion warns `alt.stale`. Your own or a reviewed text is still used (check it, then
update or delete its `sha256`); a draft is left out until you draft again. An entry whose figure
is gone is reported as `alt.unmatched` (informational) and kept.
