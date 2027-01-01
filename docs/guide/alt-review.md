# Drafting, reviewing and accepting

## The short version

```sh
cd ~/papers/sums
relatex                          # convert once: relatex needs the figures
relatex alt draft --allow-upload # draft a description per figure (asks your approval the first time)
relatex alt review               # writes alt-review.html here: open it in a browser
$EDITOR relatex/alt.toml         # correct what the drafts got wrong
relatex alt accept NAME          # replace NAME with the key of a draft you checked
relatex                          # convert again: the outputs carry the descriptions
```

You can also skip the model entirely and write the file yourself; see [the descriptions file](alt-in-latex.md#the-descriptions-file).

The directory is positional for `draft`, `rank`, `review`, `accept`, `set` and `import` (`--paper DIR` also works for the last three). `relatex lint --accessibility` lists every figure still without a description or with an unreviewed draft, and the walk-through that puts this step in its place (convert, lint, describe, reconvert, read the claims) is [Accessibility](accessibility.md). Decoration needs no description, and neither does a proof's QED mark drawn as an image: it is named "End of proof" automatically.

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

## Which figures need attention first?

Run `relatex alt rank` in the paper directory after conversion. It lists missing descriptions
and old figure matches and reuses any current AI assessments from the local project cache.
This default run stays offline. Add `--report` for JSON or `--figure NAME` to check one key.
When a finding quotes a phrase, **Found in** lists every description field
where that exact wording appears. The JSON field is `quote_location`.
The filter includes all uses of that key. A blank directory, figure, output path or
model passed explicitly to `alt rank` stops the command before any request.

To check and edit on the same offline page, run `relatex alt review --priorities`.
Open `alt-review.html` and use **Check these first**. Each matching link
leads to a figure or a specific use of a shared description. Use **Back to
priorities** after checking it. The list uses local checks and cached reviews
from the default model. Add `--model NAME` to choose another model's cache.
This option makes no new AI requests and leaves every approval unchecked.
If there is no matching field, follow the source location when available.
Expand **Without a conclusive assessment** to find pictures that still need
a manual check and read the reason for each one. These have no rank.

In the desktop Accessibility review, choose **Show priorities** to check saved text and
cached reviews from the default model. Follow a finding to its matching figure and use
**Back to priorities** to return to that finding. Press Tab to move to the next linked item.
For a later use of the same picture, the link opens **Check all uses** at
the matching placement. When the description is editable, Tab takes you
to the shared field. Check the other uses before saving a change.
If the saved text differs from the form, check the
source location in the finding. Unsaved edits stay in the form. The list clears when
figures reload. Newly received short descriptions and details open automatically. Following a finding that quotes either field reveals it again. This button never requests a new AI review or approves a description.
If a picture changes while you edit, look under **Unsubmitted edits** for a copy of the
previous wording. Copy it before closing or reloading the tab.

Expand **Without a conclusive assessment** to see which figures still need a check.
**Approve all** skips entries with a blank alternative or details that lack a short
description. If an individual approval is incomplete, saving moves focus to the field
with instructions for correcting it.

Run `relatex alt rank --html` to write `alt-rank.html` in the configured output directory.
Combining `--figure NAME` with `--html` writes `alt-rank-figure.html` separately.
Open the report in a browser and use Tab and Enter to jump from the priority list to a figure, its
caption, the current text and the reason for checking it. Each ranked item links back to its position in the list.
The page reads pictures from the selected conversion. Keep the product in place. Regenerate
the page after edits or a new conversion. Keep this local author report private.

An AI rating of **adequate** still leaves a draft unapproved. The report marks
each use of an **unapproved draft** and counts repeated uses separately.
Expand **Drafts rated adequate that still need review** to jump to those pictures.
The same group appears in `relatex alt review --priorities` and in the
desktop app after **Show priorities**. Follow a link to review the text against
the picture and its purpose. The link leaves approval unchanged. JSON reports give the count in `draft_occurrences` and mark
each active draft with `unapproved_draft`. Superseded and withheld drafts are excluded.

Expand **Without a conclusive assessment** with Space to find pending, unavailable,
failed and uncertain cases. Each link leads to the corresponding picture and its
assessment status. Follow the return link and press Tab for the next case.
The JSON field `unassessed` counts these cases. A cache warning means the
report contains results that may need another paid request to reproduce.

To ask a vision model for new assessments, set `alt_text.endpoint`, `alt_text.models` and
`alt_text.key_file` in your [global configuration](alt-reference.md#commands-settings-and-diagnostics).
The first model is the default. Use `--model NAME` to choose another, for example a different
model from the drafter. The service must accept OpenAI-compatible vision chat requests.

**Only use the next command if you can share the material and accept any service charges.**
Each request sends the displayed picture, alternative, short description, details, caption and
nearby text to your endpoint. For a panel, the request can also include its reading order,
subcaption and text printed with its group. The built-in reviewer and drafter encode the visible
pixels on white, excluding the original file metadata. Approval for drafting does not grant
permission for this command.

```sh
relatex alt rank --allow-upload --limit 3
```

This requests at most three new assessments, one at a time. The default limit is ten.
Matching results cost no new request. If more requests are waiting when you reach the
limit, the terminal and HTML report show where to continue. For example, if the next
eligible occurrence is 8, run `relatex alt rank --allow-upload --limit 3 --start-at 8`.
Keep the same model and figure filter. Each run can incur charges.

`--start-at` uses the occurrence in document order, even with `--figure`. It applies
only to new requests. Earlier local findings and saved assessments stay visible.
This lets you move past a failed request. To retry earlier figures, omit `--start-at`.
If you edit the document, check the occurrence numbers again. In the JSON report,
`next_occurrence` is zero when the limit did not hold back a request.

Use the same `--model NAME` when reading the results offline. Changing the picture,
view, description, context, reviewer, endpoint or review instructions invalidates
the cached advice. A refused or interrupted reply counts as a failed check, even if
it includes a rating. A finding also needs a readable explanation. The report leaves
these cases for manual review. Earlier cache entries without a reliable completion
check are ignored. Offline commands never request replacements.

The numbered list starts with missing alternatives, then possible factual errors, stale
descriptions, essential omissions and unclear wording. Ties follow reading order. For example,
if a plot falls from 9 to 4 but its description says “rises”, the reviewer can quote “rises”
and suggest checking the direction. Verify the claim against the picture before editing.
A model can overlook errors or flag correct text.

Repeated uses are checked in context. The panel number follows reading order and does
not imply a position on the page. Filtering by key keeps the original occurrence numbers.
For a figure laid out in a table, each panel uses the text printed in its own cell.
A table header repeated on later pages has one review entry. An inferred decorative
mark needs no draft. If the mark has meaning, use `relatex alt set` to describe it.

The report names the key, occurrence, source location
when available, and whether the text came from the export or `relatex/alt.toml`. Convert
again after editing LaTeX. In JSON, rank zero means outside the numbered list. Uncertain,
failed and pending assessments are distinct from adequate descriptions and decorative images.
No result edits text, accepts a draft, changes a review decision or affects accessibility claims.

## Reviewing and accepting

```sh
relatex alt review [DIRECTORY] [--output DIR] [--priorities [--model NAME]]
```

writes `alt-review.html` in the configured output directory, which defaults to the current
directory. The command's `--output DIR` selects the full product to read. The page links to
the displayed images in that product and checks their contents when you generate it.
Keep the product and the page in place while reviewing. If a picture is missing or has
changed, the page withholds its decision controls. Convert again and generate a fresh
review page. Open the page in a browser to review each figure offline.

- the picture, its caption and the paragraphs that cite it;
- its description and its state: **draft, not reviewed**; **reviewed**; **your text**;
  **no description**; or **file, page or crop needs checking**;
- its long description and details, and for a figure that looks complex without a long one, a
  suggestion;
- what to do next, with the exact command;
- the description, the long description and the details in **editable fields**, with an **Accept** checkbox
  for eligible entries. Figures described in LaTeX, decorative images and stale entries have no checkbox.

When the paper has [drafted math meanings](figure-descriptions.md#math-meanings), they follow the
figures on the same page and are saved in the same review file.

The desktop app runs `alt import --strict`. If a figure has changed or an edit is
incomplete, the import reports the refused decisions and leaves the saved descriptions
unchanged. Check the errors, correct the form and try again. The PDF build starts after
the import succeeds. You can also use `--strict` with the command below to require
the entire review file to succeed.

Use the same `--output DIR` on `alt accept` and `alt import` if you selected a product here.
For decisions tied to a picture, the commands check the recorded page, crop and current
display file. New review files also record a `review_id` for the saved description,
picture, caption and surrounding text. Import refuses an obsolete decision when that
context changes. Older files still use the text and picture checks. A named acceptance stops before saving if verification fails. With
`alt accept --all` or `alt import`, check `refused` for individual decisions that could
not be applied. A missing required product stops the command. Handwritten entries without
picture hashes can still be edited offline.

When a source or inferred description hides a draft, `alt accept --all` leaves the
draft untouched and lists it under `refused`. To replace a source macro deliberately,
read the draft in `relatex/alt.toml` first, then accept that figure by name. Direct
LaTeX alternatives remain protected. If only some uses have source text, inspect
**Check all uses** before approving the shared description. Without a product,
legacy drafts with no picture hash can still be accepted offline.

### Confirming one figure

If you saved a short description or details first, the review form keeps them
while you supply the missing alternative. If the picture has changed, check
the saved text against it and run `relatex alt set NAME --alt "your alternative"`.
Reopen `relatex alt review` and check the view before confirming it.

If a description needs checking, compare every part of it with the current image, page,
crop and caption. Check labels and directions in particular. If it needs correction, use
`relatex alt set`, then regenerate the review page and check the corrected wording.

When the text is accurate, copy the **one figure's** confirmation command from the
page. Run it in the paper directory. Keep the same `--output DIR` if you used one.

```sh
relatex alt review --confirm-view TOKEN
```

The token identifies the reviewed text and picture. If either changed, generate a new page
and check the figure again. Confirmation records the current view and date. A model draft
becomes reviewed. Author and reviewed text keep their provenance. Convert again to carry
the description into the outputs. Restart any open local review session after making changes.

This works offline. Each confirmation applies to one figure used once. Repeated placements
need checking in every context, and a sampled verdict cannot transfer to a different picture.
Neither ordinary acceptance nor editing the wording updates a stale view.
If an old entry says `decorative = true`, screen readers skip the picture even
after you add text with `relatex alt set`. The command warns you when that setting
is still active. Review the current picture. For an outdated decoration or sampled
approval, replace the entire entry in `relatex/alt.toml` with a new author entry.
For example, a replacement graph might need just these two lines.

```toml
[figs.plot]
alt = "The measured value rises from 4 to 9."
```

Use your own key and wording. Leave out the previous hash and approval fields.
If the new picture is purely decorative, use `decorative = true` instead of
`alt`. Convert again and check the result.

For repeated inclusions with a stale description, give each use its own
`alt={...}` in `\includegraphics` and convert again. A direct alternative
takes precedence over the saved description.

### When a picture appears several times

A single key can cover several placements. Open **Check all uses** on the review
page or in the desktop app to compare their captions and nearby text. A direct
source description stays in place. When a later use lacks a description, the
review fields let you supply the missing text. A shared author decision can
replace a source macro. Each placement shows the active saved alternative when that happens. If two uses need different wording, give each its own
description in the LaTeX source.

Even two identical display files can come from different pages or crops.
If a key covers different views, the review tools cannot approve them
together. Use separate source alternatives for those placements and
convert again. A placement with its own direct source alternative can
keep it while you review the remaining uses.

### Reviewing in bulk on the page

Read each draft against its figure. Tick *Accept this description* if the wording is right.
Editing a field selects that decision automatically. *Tick every draft* selects complete
drafts together once you have read them. It skips incomplete drafts and keeps your choices.

After the acceptance checkbox, press Tab and follow **Go to the Save button**.
This moves focus without saving or changing your selection. Press Enter on
**Save the review file** to check the selected entries. Each needs a description. Add a short
description if you supply details. If a field needs work, focus moves to it and the page
explains what to do. Correct it or uncheck that decision, then save again.

If you reload the page or come back to it in the same tab, your unsaved figure texts and ticks are put back and the
page says so. When the page was written again, an edit returns only to its own figure, and only if the figure's
picture and text are the same as before. Answers about math meanings are not put back.

Your browser downloads `alt-review.toml` with the selected figures. To apply those decisions
in the paper directory, run either command below.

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
- if `relatex/alt.toml` changes **while the command runs**, it stops and saves nothing. Run it again.

The saved file records, for each ticked figure, the text the page showed beside your text, so
reLaTeX can tell an accepted draft from an edited one and never marks a text you did not see as
reviewed. It is not a `relatex/alt.toml` (it begins with a `[review]` table): saved over the
descriptions file by mistake, it is refused (`alt.invalid`) rather than taken for your descriptions.
The page's script only builds that file; with scripts off the page still shows everything, and the
commands below do the same work.

### One description for a figure of many pictures

A comparison figure can hold dozens of small pictures. Read one by one they say little, so one
description can stand for the whole figure:

```toml
[figs.result-01]
alt = "Five inputs in rows, six methods in columns; only the last method keeps the thin lines."
covers = "figure"
```

The entry is named after one picture of the figure. A screen reader reads the text once, at the
figure's first picture, and skips the others. `relatex alt set result-01 --alt "…" --whole-figure`
writes the same entry.

A figure of nine or more pictures, with no description yet and few labels of its own such as
"(a) Input", is drafted and reviewed this way by itself. The drafting command then sees the
figure as printed, with the heads of its rows and columns. For a smaller figure, write the entry
yourself. If you prefer a text for each picture, describe the pictures as usual without `covers`.

### Reviewing in the file

To write a text without opening the file, `relatex alt set NAME [DIRECTORY] --alt "…"`, `--long "…"` or
`--details "…"` (`--paper DIRECTORY`; `--long ""` or `--details ""` removes it) changes that line of the entry
and keeps the rest; a draft stays a draft until you accept it.

If an editor flags invisible characters, replace the field with readable text or
clear an optional field. A direction mark or a zero-width space alone counts as
a missing alternative. Joiners and direction marks within text are preserved.

Read each draft against its figure in the current export. Correct the `alt` text in
`relatex/alt.toml` where it is wrong. If the page flags an uncertain match, follow
[Confirming one figure](#confirming-one-figure). Use `--all` only when you have checked every
draft in the file against its current picture.

```sh
relatex alt accept disk voronoi-3        # these figures
relatex alt accept --all                 # current drafts shown for review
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
| JSON / bundle | the image span's `alt`, `long_description`, `description_details` or `decorative`, and `alt_provenance` (`source`, `source_macro` for `\relatexalt`, `inferred` for a small icon named after its file, `author`, `model`, `reviewed` or `sampled`) |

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
| `image_alternatives` | 1.1.1 | every image has a text alternative (drafts count) or is marked decorative |
| `image_drafts_reviewed` | 1.1.1 | no alternative is an unreviewed model draft |

Open model drafts block the claim. Drafts closed by sampled acceptance are marked `sampled` in
the report. AI reviewed those drafts and the author checked a sample.

**When a figure needs checking**, the conversion warns `alt.stale`. The file may have changed,
a different page, crop or orientation may be in use, or an older entry may lack a record of the original view.
The tools record rotation in quarter turns. Check older descriptions of rotated pictures
for directions such as “left” or “above”. An older record cannot establish the original rotation.
One file can supply several figures. Compare the description with the displayed picture
in `relatex alt review`. Author, reviewed and sampled text remains in use. Correct it with
`relatex alt set` if needed. A draft with an uncertain match is withheld. [Confirm the view](#confirming-one-figure)
where offered, or redraft and review the result. An entry whose figure is gone is reported as `alt.unmatched` and kept.
