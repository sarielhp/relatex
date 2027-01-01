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

Only what the typesetting cannot show: figure descriptions, the document language, table header rows, a title, and
whether colour carries meaning. `relatex lint --accessibility` lists each open item with its source line.
Fix them in your LaTeX, or keep descriptions in a file beside the paper, and convert again.

Details: [Instructor walkthrough](../compliant/walkthrough.md) and [Accessible document](../guide/accessible-document.md).

<a id="math"></a>
## 4.3 How do screen readers read the math?

Every formula is MathML, which math-aware screen readers speak. reLaTeX tidies the markup for speech and adds
the meaning of your own macros where the source makes it clear. When a macro could mean different things, you
state its spoken name once, in the paper's own files. It also adds a plain-text alternative for software that
cannot read MathML. Some older readers need an add-on.

Details: [When formulas are silent](../guide/reading-formulas.md) and [what reLaTeX does without you](../guide/accessibility-checks.md#what-relatex-does-without-you).

<a id="tagged-pdf"></a>
## 4.4 Can I get an accessible PDF?

Yes: `relatex paper.tex --pdf-ua` (or `--accessible`) tags your ordinary PDF from the verified document, so the
pages look unchanged, and checks it with veraPDF when installed. It writes `paper-tagged.pdf` so your own PDF
is never replaced. If it cannot prove the tagging, it reports that rather than guess.

Details: [Tagged PDF](../guide/tagged-pdf.md).

<a id="ai"></a>
## 4.5 Does it send my figures to an AI service?

Not by default. Figures leave your machine only if you set up a model yourself and ask for its help (`relatex alt draft`, `alt describe`, or
`alt rank` with a model), and drafting for a paper asks for your approval first. A draft is marked as a draft and never counts as a real
description until a person accepts or edits it. You can use a model on your own machine instead, and then no
approval is needed.

Details: [Figure descriptions](../guide/alt-drafting.md#approval-sending-figures-off-your-machine).

<a id="readers"></a>
## 4.6 What do I tell the people who read the result?

Send them the web page first; it works best with screen readers. A page for readers says which file to open with what, which keys lead through
it, and what to do when formulas are silent.

Details: [Reading the result](../guide/reading.md).

<a id="evidence"></a>
## 4.7 Our accessibility office wants evidence. What do I give them?

The file `html/accessibility.html`. It names the standard each output was measured against, says "Claimed" or "Not claimed" with the reasons,
lists what is open, and says where each description came from. They can repeat the checks with programs of their own: axe-core for the page,
veraPDF for the PDF, EPUBCheck and Ace for the EPUB. No program can say whether a description is good; that needs a person.

Details: [What is checked](../guide/accessibility-checks.md).
