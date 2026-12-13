// Helpers for a paper converted from LaTeX by relatex (prefix.typ). main.typ imports them and
// applies the rules with `#show: relatex-setup`: show and set rules of an imported module do not apply to
// the importer, so they are the function relatex-setup, which wraps the paper.

// A theorem-like environment: a numbered block with a bold head, like amsthm's.
// A restated theorem (thm-restate) shows its number again without counting; one with a label (referable) is
// numbered by that number so a reference reads it, and counts nothing.
#let ltd-theorem(kind, supplement, numbering: "1", body-style: emph, head-style: strong) = (body, title: none, number: auto, restated: false, referable: false, lead: none) => figure(
  kind: kind, supplement: supplement, outlined: false,
  numbering: if (restated and not referable) or number == none { none } else if number == auto { numbering } else { _ => number },
  block(width: 100%, align(left, {
    head-style({
      // A head that prints its number first (amsthm's \swapnumbers) opens with it, as printed.
      if lead != none { lead; [ ] }
      supplement
      if lead == none and number != none [ #context counter(figure.where(kind: kind)).display(if number == auto { numbering } else { _ => number })]
    })
    if title != none [ (#title)]
    head-style[.]
    [ ]
    body-style(body)
    // A restatement a reference points to counts as a figure, then gives the count back.
    if restated and referable { counter(figure.where(kind: kind)).update(n => n - 1) }
  })),
)
// A proof a heading interrupted is set in parts: the first has the head and no end mark, a later one no head, the
// last one the end mark.
#let proof(body, title: [Proof], head: true, qed: true) = block(width: 100%, {
  if head {
    emph(title)
    [. ]
  }
  body
  if qed {
    h(1fr)
    sym.square.stroked
  }
})

#let abstract(body, title: [Abstract]) = block(width: 100%, inset: (x: 2em), {
  align(center, strong(title))
  parbreak()
  body
})

// A bibliography entry printed with the label the paper printed ([12], [ADM25]), or none
// (author-year).
#let bibitem(printed, body) = figure(kind: "ltd-bibitem", supplement: none, outlined: false,
  numbering: if printed == none { none } else { _ => printed },
  block(width: 100%, align(left, if printed == none { body } else [\[#printed\] #body])))
// An author-year citation as the paper printed it, linked to its first entry.
#let citeas(..args) = { let a = args.pos(); link(a.first(), a.last()) }

// The heading numbering segment (main matter, an appendix in letters).
#let ltd-segment = state("ltd-segment", "main")

// The rules every paper converted by relatex shares, applied to the paper that follows `#show: relatex-setup`.
#let relatex-setup(body) = {
  set ref(supplement: none)
  // \ref to a labelled footnote prints its number as text, not another footnote mark.
  show ref: it => if it.element != none and it.element.func() == footnote {
    link(it.element.location(), context numbering(it.element.numbering, ..counter(footnote).at(it.element.location())))
  } else { it }
  // The equation numbering carries its own parentheses, so a reference to one prints "(1.3)": LaTeX's \ref prints
  // "1.3" and \eqref "(1.3)", the writer sets the source's own parentheses around the reference, and the
  // reference itself leaves its outer pair off (Eq. ((1.3)) otherwise). Only a reference without a supplement:
  // with one, the regex would take the closing parenthesis of "Equation (1)".
  show ref: it => if it.element != none and it.element.func() == math.equation and it.element.numbering != none and it.supplement == none {
    show regex("^\\(|\\)$"): ""
    it
  } else { it }
  // Theorem kinds are ltd-thm-<counter>: environments sharing a LaTeX counter share a kind. A theorem breaks
  // across pages as LaTeX's does: a figure does not, and a body longer than a page was clipped (papers6/1383).
  show figure: it => if type(it.kind) == str and it.kind.starts-with("ltd-thm") { set block(breakable: true); it.body } else { it }
  show figure.where(kind: "ltd-bibitem"): it => it.body
  body
}
