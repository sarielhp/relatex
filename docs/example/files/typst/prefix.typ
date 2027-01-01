// Helpers for a paper converted from LaTeX by relatex (prefix.typ). main.typ imports them and
// applies the rules with `#show: relatex-setup`: show and set rules of an imported module do not apply to
// the importer, so they are the function relatex-setup, which wraps the paper.

// The room above and below a display, a theorem, a proof and a figure in the text. It is what Typst leaves between blocks by itself,
// and what LaTeX's skips come to with the depth of the line above: main.typ's distance of paragraphs, which is that of blocks too,
// is the one between lines where an indent marks the paragraphs.
#let ltd-room = 1.24em

// A theorem-like environment: a numbered block with a bold head, like amsthm's.
// A restated theorem (thm-restate) shows its number again without counting; one with a label (referable) is
// numbered by that number so a reference reads it, and counts nothing.
#let ltd-theorem(kind, supplement, numbering: "1", body-style: emph, head-style: strong, ends: [.]) = (body, title: none, number: auto, restated: false, referable: false, lead: none, mark: none, stop: auto) => figure(
  kind: kind, supplement: supplement, outlined: false,
  numbering: if (restated and not referable) or number == none { none } else if number == auto { numbering } else { _ => number },
  block(width: 100%, spacing: ltd-room, align(left, {
    head-style({
      // An ornament before the head (LIPIcs's "▶"), as printed.
      if mark != none { mark; [ ] }
      // A head that prints its number first (amsthm's \swapnumbers) opens with it, as printed.
      if lead != none { lead; [ ] }
      supplement
      if lead == none and number != none [ #context counter(figure.where(kind: kind)).display(if number == auto { numbering } else { _ => number })]
    })
    if title != none [ (#title)]
    // The head ends as printed: with a full stop, a colon or nothing.
    let closing = if stop == auto { ends } else { stop }
    if closing != none { head-style(closing) }
    [ ]
    body-style(body)
    // A restatement a reference points to counts as a figure, then gives the count back.
    if restated and referable { counter(figure.where(kind: kind)).update(n => n - 1) }
  })),
)
// A proof a heading interrupted is set in parts: the first has the head and no end mark, a later one no head, the
// last one the end mark, an open square unless the paper prints another.
#let proof(body, title: [Proof], head: true, qed: true, mark: sym.square.stroked) = block(width: 100%, spacing: ltd-room, {
  if head {
    emph(title)
    [. ]
  }
  body
  if qed {
    h(1fr)
    mark
  }
})

// A display with the end mark of its proof (\qedhere): at the right margin on the display's line, left of a number
// printed there (tag), or on a line below where the display leaves it no room.
#let ltd-end-marked(display, mark, tag: none) = block(width: 100%, spacing: ltd-room, layout(size => {
  if (size.width - measure(display).width) / 2 < measure(mark).width + measure(h(0.3em)).width {
    display
    align(right, mark)
  } else {
    display
    place(right + horizon, dx: if tag == none { 0pt } else { -(measure(tag).width + 0.8em) }, mark)
  }
}))

#let abstract(body, title: [Abstract]) = block(width: 100%, inset: (x: 2em), {
  align(center, strong(title))
  parbreak()
  body
})

// A bibliography entry printed with the label the paper printed ([12], [ADM25]; open and close: the marks round
// another one, 12. or 12), or none (author-year).
#let bibitem(printed, body, open: "[", close: "]") = figure(kind: "ltd-bibitem", supplement: none, outlined: false,
  numbering: if printed == none { none } else { _ => printed },
  block(width: 100%, align(left, if printed == none { body } else [#open#printed#close #body])))
// An author-year citation as the paper printed it, linked to its first entry.
#let citeas(..args) = { let a = args.pos(); link(a.first(), a.last()) }

// A float of a two-column page; height is the page's text height. Typst cuts the frame of a block that a column is
// too short for to the column's height and takes it to fit, so in a last column that a float across the columns
// shortened it runs off the page. A float in the text (placement: none) is a block of its measured height, which
// goes on to the next column with room. A placed float has pairs of empty floats before it: each takes its room and
// gives it back, so the float is no longer first in its column and goes on; a pair serves one page. A float taller
// than a whole column is scaled to fit, its caption with it.
#let ltd-float(height, body, placement: auto, scope: "column") = {
  let gap = 1.5em
  if placement == none {
    return context {
      let part(length, of) = { let whole = length + 0% + 0pt; whole.ratio * of + whole.length.to-absolute() }
      let margin(..names) = {
        let given = page.margin
        if type(given) == dictionary { given = names.pos().map(name => given.at(name, default: none)).find(it => it != none) }
        if given in (none, auto) { 2.5 / 21 * calc.min(page.width, page.height) } else { part(given, page.width) }
      }
      let across = page.width - margin("left", "inside", "x", "rest") - margin("right", "outside", "x", "rest")
      let column = (across - part(columns.gutter, across) * (page.columns - 1)) / page.columns
      let whole = block(width: column, body)
      let tall = measure(whole).height
      let share = calc.min(1, height / calc.max(tall, 1pt))
      block(width: 100%, height: tall * share, breakable: false, if share == 1 { body } else {
        align(center, scale(x: share * 100%, y: share * 100%, reflow: true, whole))
      })
    }
  }
  let tall(size) = measure(block(width: size.width, body)).height
  let need(size) = calc.min(tall(size) + gap.to-absolute(), height - 0.5pt)
  let empty(amount) = place(top, float: true, clearance: 0pt, layout(size => v(amount(size))))
  if scope == "column" {
    for _ in range(3) {
      empty(size => calc.min(need(size), size.height))
      empty(size => if need(size) <= size.height { -need(size) } else { 0.2pt - size.height })
    }
  }
  place(placement, float: true, scope: scope, clearance: gap, layout(size => {
    let share = (size.height - gap.to-absolute() - 0.5pt) / calc.max(tall(size), 1pt)
    if share >= 1 { body } else {
      let whole = block(width: size.width, body)
      block(width: size.width, align(center, scale(x: share * 100%, y: share * 100%, reflow: true, whole)))
    }
  }))
}

// A table cell that LaTeX set on one line in a column of fixed width. Typst's fonts can be a little wider: the line
// then runs on into the padding, as LaTeX's own does, where one letter would be a second line of the row.
#let ltd-line(body) = layout(size => {
  let width = measure(body).width
  if width > size.width and width <= 1.15 * size.width { box(width: width, body) } else { body }
})

// A formula with a fraction, a matrix or limits in a line of text. Typst cuts 0.7 of the distance between the lines off a formula's
// top and bottom: the fractions of two lines ran into each other. Here half of it is cut, less half a point: two formulas stay one
// point apart, TeX's \lineskip. A box of no width in the formula has its height and its depth, with the difference. The depth is what
// the formula adds to a box that is higher than it and stands on the line.
#let ltd-tall(body) = context {
  let spare = 0.2 * par.leading + 0.5pt
  let high(it) = measure({ set par(leading: 0pt); it }).height
  let roomy(it) = if it.func() == math.equation {
    let depth = high(math.equation(block: false, it.body + box(width: 0pt, height: 1000pt))) - 1000pt
    math.equation(block: false, it.body + box(width: 0pt, height: high(it) + 2 * spare, baseline: depth + spare))
  } else { it }
  if body.has("children") { body.children.map(roomy).join() } else { roomy(body) }
}

// A formula among struck-out words: Typst's #strike draws no line through one. The line is as wide as the formula.
#let ltd-struck(formula) = context {
  let width = measure(formula).width
  math.equation(block: false, math.cancel(formula.body, angle: 90deg, length: width))
}

// A listing set at a size whose columns are as wide as in print. Where the place is narrower than in print, the size is
// the one at which a line of so many columns fits: code is not broken where LaTeX did not break it.
#let ltd-listing(size, columns, body) = layout(space => {
  let line = measure(text(font: "DejaVu Sans Mono", size: size, "0" * columns)).width
  let size = if line > space.width { 0.999 * size * (space.width / line) } else { size }
  show raw: set text(size: size)
  body
})

// The heading numbering segment (main matter, an appendix in letters).
#let ltd-segment = state("ltd-segment", "main")

// The rules every paper converted by relatex shares, applied to the paper that follows `#show: relatex-setup`.
#let relatex-setup(body) = {
  // Typst has every pair of brackets grow with what is between them, LaTeX only those of \left and \right. In a line of text the
  // others have the height of a letter, and one that grows has its printed height with it.
  set math.lr(size: 1em)
  show math.equation.where(block: true): set math.lr(size: 100%)
  show math.equation.where(block: true): set block(spacing: ltd-room)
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
  show figure: it => if type(it.kind) == str and it.kind.starts-with("ltd-thm") { set block(breakable: true); it.body } else if it.placement == none {
    v(ltd-room, weak: true)
    it
    v(ltd-room, weak: true)
  } else { it }
  show figure.where(kind: "ltd-bibitem"): it => it.body
  body
}
