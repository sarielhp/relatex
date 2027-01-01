# Diagnostics

reLaTeX does not stop when it cannot reproduce something. It writes the export and reports each
loss as a diagnostic, the way a compiler reports warnings: a stable code, a level, a message and
where it happened.

## The five levels

| Level | Meaning |
|---|---|
| `fatal` | No output was produced. |
| `error` | The output says something the paper does not: content lost, garbled or wrong. |
| `alert` | All content is present, but a reader clearly notices the degradation. |
| `warning` | Noticeable only on careful comparison with the PDF. |
| `whatever` | Not visible, or informational; hidden by default. |

A conversion that fails outright (TeX error, missing main file) is not a diagnostic: reLaTeX stops
with `Conversion failed:` in human mode or `relatex: error:` with `--report`, and exit status 1 ([Troubleshooting](troubleshooting.md)).

## Reading the report

The default terminal summary shows up to ten `fatal` or `error` diagnostics on stderr and counts
errors and warnings. With `--report`, diagnostics at `warning` and above print on stderr, most
severe first. Identical lines are grouped with a count:

```text
page 3 · label sec:x: alert[label.unresolved_owner]: ...
paper: warning[language.undeclared]: the source declares no language with a known tag (babel, polyglossia or a class option), and the text is not certainly in one; the export is marked as English (en)
page 1: warning[figure.source_unsupported]: a picture the converter cannot read is not reproduced (...) (×2)
```

The part before the level says where: a page, a label, a reference, a node, or `paper` for the whole document.
On a colour terminal only the level word is coloured; set `NO_COLOR` to turn colour off.

The JSON run report on stdout repeats the counts per level (`"diagnostics"`) and these lines
(`"diagnostic_lines"`). The complete list, including `whatever` entries, is in the attempt
directory named by the report path, in `layers/03-reconcile/diagnostics.json`.

The default human output returns 0 when the products were written. With `--report`, a full
conversion normally returns 3 for unverified parts, even with no warnings.

## What to do about the common ones

**`language.undeclared`** (warning). Declare the document language, so screen readers pronounce
it correctly: `\usepackage[english]{babel}`, `\usepackage{polyglossia}\setdefaultlanguage{english}`,
or a language class option. Most papers have this.

**`reference.unresolved`, `label.unresolved_owner`, `label.ambiguous`** (alert). A reference prints
as plain text. Check that each `\label` follows the thing it names (after `\caption`, inside the
equation) and that no label is defined twice.

**`citation.unverified`** (alert). Citations and the bibliography print without links. reLaTeX could
not verify which entry each citation names; the text is still complete.

**`table.unmodeled`** (alert). A table is read as text without its grid. Unusual table packages or
tables built from boxes cause it.

**`math.unmapped_glyph`, `text.unmapped_glyph`** (error). A glyph's font has no Unicode mapping, so
it prints as the replacement character (U+FFFD). Find the symbol from the location in the
message, and set it with a font or package that gives it a Unicode mapping.

**`math.negation_lost`** (error). The PDF prints a slash through a sign of the formula (`\not`, `\slashed`), and the export
could not put it on the same sign, so the formula may say the opposite of the paper. The message names the formula
and its source line. Write the negation with a command of its own there (`\nleq`, `\nvDash`, `\neq`), and a slashed letter
as `\slashed{p}` (the `slashed` package).

**`math.letter_style_lost`** (alert). The PDF prints letters of a formula in bold or in another alphabet, and the export has them
plain, so a bold vector may look like a number. The message names the letters and the first such formula. Unicode may have no
such letter (a small Greek letter in a blackboard font), or one word is half bold: write the letter with a command of a usual
package (`\mathbf`, `\mathbb`, `\bm`), or the word in one style.

**`text.paragraph_incomplete`** (error). Text is missing from the output. Report it with the
source; it is a converter limitation.

**`figure.rendered_from_pdf`** (warning). A TikZ or other drawing without an image file is shown as
a crop of the PDF. Labels are selectable where `figure.picture_text` reports verified SVG text.

**`color.low_contrast`** (warning). A text colour of yours is too light to read on the page, or on the coloured box it is set on; the
light theme shows it slightly darker. See [Accessibility](accessibility-checks.md#what-relatex-does-without-you).

**`fonts.source_unavailable`** (warning). Your fonts could not be linked; the browser substitutes
its own. The text is complete.

**`browser.unverified`** (whatever). `--verify-browser` was asked for but no browser answered.
Check `browser.endpoint` or Chromium ([Configuration](configuration.md#browser)).

**`accessibility.violations`** (whatever). axe-core or reLaTeX's own checks found accessibility
gaps. Read `accessibility.json` in the product ([Accessibility](accessibility.md)).

**`alt.unreviewed`** (warning). Some figures are described by model drafts you have not
accepted yet. Run `relatex alt review`, then `relatex alt accept`
([Figure descriptions](figure-descriptions.md)).

**`layout.absent`, `synchronization.absent`** (alert). The page layout or the source map could not be proven, so
the export ships without the layout view or without click-to-source. The reason is in the folder that the run report names; see
[Troubleshooting](troubleshooting.md).

**`citation.undefined`** (alert). A cited key has no bibliography item: TeX printed `?` for it, and the export keeps
it as plain text. Check the `.bib` entry and the key's spelling.

**`input.*`** (warning, or `fatal` for `input.unsafe`). A file in the source directory was left out of the snapshot,
or its name cannot be stored (a link that dangles, a name with a backslash, a reserved Windows name). Rename or copy the
file into the paper.

Every code, with its level and meaning, is listed in the [diagnostic code reference](diagnostic-codes.md).
