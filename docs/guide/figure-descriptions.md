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
| [Which figures need attention first?](alt-review.md#which-figures-need-attention-first) | `alt rank` for local checks and optional AI review, `alt review --priorities` to edit in priority order |
| [Reviewing and accepting](alt-review.md) | `alt draft`, `alt review`, `alt accept`, what the export and the report show |
| [Reference](alt-reference.md) | entry keys, commands, settings, diagnostics |

The design and its reasons are in the design FAQ: [who writes figure descriptions](../design-faq.md#figure-descriptions)
and [how an author steers a conversion](../design-faq.md#author-input).
