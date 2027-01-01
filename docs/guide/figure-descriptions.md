# Figure descriptions

> **Just need to add alt text quickly?** See [Add Figure Descriptions (Alt Text)](../compliant/alt-text.md) (1-minute recipe).

A reader who cannot see your figures hears or reads, in their place, a short text you give each one: its
*text alternative*. WCAG Level AA (criterion 1.1.1; check your institution's official guidance, such as
[UIUC: Alternative Text for Images](https://digitalaccessibility.illinois.edu/getting-started/accessibility-fundamentals/alternative-text-images))
generally calls for one on every figure that carries information. reLaTeX cannot know what your figures are for,
so it marks every figure without one and reports it in the accessibility report.

A figure's description comes from the first of these that has one:

1. a key on the graphic in your LaTeX (`alt=`, `actualtext=`, `artifact`);
2. reLaTeX's `\relatexalt` in the figure (an entry of yours in `relatex/alt.toml` replaces it);
3. acmart's `\Description`;
4. an entry in `relatex/alt.toml`, the descriptions file beside your paper: written by you, drafted by a
   model and reviewed by you, or a draft still waiting for review.

`relatex lint --accessibility` lists the figures that have none; `--annotate DIR` writes a copy of your source with
`alt={TODO: …}` or `alt={DRAFT: …}` placeholders to fill in ([Accessibility](accessibility.md#2-lint-what-is-open-in-your-source)).

| Page | What it covers |
|---|---|
| [Descriptions in your LaTeX](alt-in-latex.md) | `alt=`, `\Description`, `\relatexalt`, long descriptions, the descriptions file `relatex/alt.toml` |
| [What makes a good description](alt-good-descriptions.md) | writing for a mathematical figure; what the drafting prompt asks |
| [Drafting with a model](alt-drafting.md) | the drafting command, the service and its key, privacy and upload approval |
| [Which model?](alt-models.md) | how seventeen models did on up to forty figures |
| [Which figures need attention first?](alt-review.md#which-figures-need-attention-first) | `alt rank` for local checks and optional AI review, `alt review --priorities` to edit in priority order |
| [Reviewing and accepting](alt-review.md) | `alt draft`, `alt review`, `alt accept`, what the export and the report show |
| [Reference](alt-reference.md) | entry keys, commands, settings, diagnostics |

The design and its reasons are in the design FAQ: [who writes figure descriptions](../design-faq.md#figure-descriptions)
and [how an author steers a conversion](../design-faq.md#author-input).

## Math meanings

A formula part such as `^\top`, `\bar x` or `\norm{.}` can mean more than one thing. HTML and EPUB
MathML carry the meaning as `intent` only when it is known. `relatex math draft` asks a model what
the ambiguous parts of the last conversion mean; the conversion itself never calls a model.

```
relatex math draft [DIRECTORY] [--model NAME] [--limit N] [--dry-run] [--allow-upload] [--output DIR]
relatex math review [DIRECTORY]              # the review page, and each meaning with its name
relatex math confirm NAME... [DIRECTORY]     # the drafted meaning is right
relatex math correct NAME [DIRECTORY] --concept CONCEPT
relatex math reject NAME... [DIRECTORY]      # it does not mean that; --all: none of the part's suggestions
```

- The model chooses from a fixed vocabulary of concepts and gives up to three suggestions for a part of a
  formula, best first, each with its own evidence and confidence. A part gets suggestions only when at
  least one has high confidence.
- Drafts go to `relatex/math-meanings.toml` with `status = "drafted"`, one entry per suggestion with its
  `rank`. You decide on the review page or by command.
- The review page is the one figures use: `relatex math review` and `relatex alt review` both write
  `alt-review.html`. It asks one question per part: the formula with the part outlined, how the part reads
  as written, a link to the formula in the paper, and each suggestion in plain words with the sentence its
  evidence comes from. Parts held back from the export come first, then the marks and scripts most often
  misread.
- Choose a suggestion, **another meaning** from the list (it offers only meanings whose operands the part
  shows, the usual ones first), **none of these**, or decide later. Then **Save the review file** and run
  `relatex alt import FILE`. Figure and math decisions travel in the same file, and you can save and import
  the same page again. *Tick every draft* never decides a math meaning.
- An import refuses a decision when the suggestions for the part changed after the page was written; with `--strict` it
  then saves nothing. Confirming or correcting needs the formula in the last conversion.
- A part has one meaning. When you confirm or correct one, the other suggestions stay in the file as
  drafts, unused; reject the meaning later and you can choose among them again. You
  can change a decision later with the same commands, which print what the part now means. `--args` on
  `math correct` names the arguments by node path when the notation does not show them.
- Confirmed and corrected meanings reach the MathML as `intent`, and so does the
  first suggestion for a part when it has high confidence and no other suggestion for the part does.
  Transpose, Hermitian transpose and adjoint always wait for your confirmation. An
  `intent` you wrote in the source always wins.
- reLaTeX never overwrites a decision of yours. It never asks again about a part you gave a meaning. A
  rejection blocks only that meaning: when you reject every suggestion for a part, the next
  `relatex math draft` may suggest others. Your comments and layout in the file
  stay, and a decision is not saved when someone else changed the file at the same moment.
- Diagnostics: `math.unreviewed` (a draft awaits review), `math.held` (kept back until confirmed),
  `math.stale` (the formula changed), `math.dropped` (an entry could not be used; the message
  names it) and `math.invalid` (an
  entry is malformed).
- Sending formulas and their surrounding text to the endpoint needs your approval, recorded once per
  paper with `--allow-upload`. This approval is separate from the one for figures. `--dry-run` writes
  nothing; `--limit N` sends at most N formulas per run.

Settings: [`math_meanings`](configuration.md#math_meanings).
