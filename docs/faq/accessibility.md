# Accessibility

[FAQ index](index.md)

<a id="meets-requirements"></a>
## 4.1 Will the output meet my institution's accessibility requirements?

It aims at WCAG 2.2 Level AA for HTML and EPUB, EPUB Accessibility 1.1, and PDF/UA-2 for the tagged PDF.
`--accessible` measures each output and the report says "claimed" or "not claimed" with the reasons. It claims
only what its checks support. Automated checks cannot prove accessibility, so this is not a certification;
confirm the rules your institution applies.

Details: [Accessibility](../guide/accessibility.md).

<a id="author-tasks"></a>
## 4.2 What do I have to do myself?

Only what the typesetting cannot show: figure descriptions, the document language, table header rows, and
whether colour carries meaning. `relatex lint --accessibility` lists each open item with its source line.
Fix them in your LaTeX, or keep descriptions in a file beside the paper, and convert again.

Details: [Instructor walkthrough](../compliant/walkthrough.md) and [Accessible document](../guide/accessible-document.md).

<a id="math"></a>
## 4.3 How do screen readers read the math?

Every formula is MathML, which math-aware screen readers speak. reLaTeX tidies the markup for speech and adds
the meaning of your own macros where the source makes it clear. When a macro could mean different things, you
state its spoken name once, in the paper's own files. It also adds a plain-text alternative for software that
cannot read MathML.

Details: [Accessibility](../guide/accessibility-checks.md#what-relatex-does-without-you).

<a id="tagged-pdf"></a>
## 4.4 Can I get an accessible PDF?

Yes: `relatex paper.tex --pdf-ua` (or `--accessible`) tags your ordinary PDF from the verified document, so the
pages look unchanged, and checks it with veraPDF when installed. It writes `paper-tagged.pdf` so your own PDF
is never replaced. If it cannot prove the tagging, it reports that rather than guess.

Details: [Tagged PDF](../guide/tagged-pdf.md).

<a id="ai"></a>
## 4.5 Does it send my figures to an AI service?

Not by default. Figures leave your machine only if you ask for drafted descriptions with `relatex alt draft`,
and only after you approve the upload for that paper. A draft is marked as a draft and never counts as a real
description until a person accepts or edits it. You can use a model on your own machine instead, and then no
approval is needed.

Details: [Figure descriptions](../guide/alt-drafting.md#approval-sending-figures-off-your-machine).
