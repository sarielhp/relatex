// Converted from LaTeX by relatex. Compile with:
//
//     typst compile --ignore-system-fonts main.typ

#import "prefix.typ": *
#show: relatex-setup

#set text(lang: "en", size: 10.91pt)
#set page(width: 612pt, height: 792pt, margin: (left: 79.55pt, right: 79.1pt, top: 106.83pt, bottom: 79.2pt), columns: 1, footer: context if here().page() == 1 { align(center)[#context counter(page).display()] } else if calc.odd(here().page()) { none } else { align(center)[#context counter(page).display()] })
#show <ltd-nonumber>: set math.equation(numbering: none)
#show <ltd-aligned>: set math.equation(numbering: none)
#let ltd-tag-below = state("ltd-tag-below", true)
#show math.equation.where(block: true): it => context if it.has("label") and it.label == <ltd-measure> { it } else {
  let numbered = it.numbering != none
  layout(size => {
    let body = measure([#math.equation(block: true, numbering: none, it.body) <ltd-measure>]).width
    let gap = measure([m]).width
    let tag = if numbered { numbering(it.numbering, ..counter(math.equation).at(it.location())) } else { none }
    let tagged = numbered and ltd-tag-below.at(it.location())
    let tag-width = if numbered { measure(tag).width } else { 0pt }
    let needed = body + if numbered { 2 * tag-width + 2 * gap } else { 0pt }
    // Wider than the column, as Typst's layout judges fitting (Abs::fits: 1e-4pt slack, typst-library
    // layout/abs.rs): a display that fits by construction (ltd-aligned-tags) is not caught by rounding.
    if body > size.width + 0.0001pt {
      // Wider than the column: a display is never wrapped, so it is scaled down to the container
      // (numbering, label and tag column kept: the element itself is scaled, in a box as wide as it
      // and its tag need).
      let f = size.width / needed
      let fits = none
      if block.breakable {
        // One that breaks across pages (keepMerged) is not boxed: its text is set smaller, to the size whose
        // width (scaling text plus fixed spaces, measured at 1 and f) fits. A display whose width does not
        // scale with its text (an image) keeps the box.
        let at(s) = measure([#set text(size: s * text.size); #math.equation(block: true, numbering: none, it.body) <ltd-measure>]).width
        let per = (body - at(f)) / (1 - f)
        let extra = if numbered { 2 * tag-width + 2 * gap } else { 0pt }
        if per > 0pt {
          let s = (size.width - (body - per)) / (per + extra)
          if s > 0 and at(s) + s * extra <= size.width + 0.0001pt { fits = s }
        }
      }
      if fits != none { text(size: fits * text.size, it) } else {
        scale(x: f * 100%, y: f * 100%, reflow: true, box(width: needed, it))
      }
    } else if tagged and needed > size.width {
      block(width: 100%)[ #math.equation(block: true, numbering: none, it.body) #v(0.7em) #align(right)[#tag] #v(0.7em) ]
    } else { it }
  })
}

#let ltd-aligned-tags(tags, plain, tagged, gathered: false, indent: none) = context {
  // The lines of a gather, each with a middle of its own.
  let formula = if plain.body.func() == math.equation { plain.body.body } else { plain.body }
  let lines = if gathered and formula.has("children") {
    let found = ((),)
    for part in formula.children {
      if part.func() == linebreak { found.push(()) } else { found.last().push(part) }
    }
    found.map(line => math.equation(block: true, numbering: none, line.join()))
  } else { (plain,) }
  let lead(at) = if gathered { lines.map(at) } else { at(plain) }
  if not ltd-tag-below.get() { tagged(lead(_ => 0pt), 0pt) } else {
    layout(size => {
      let gap = measure([m]).width
      // The tagged display itself is measured with no pad: its tag column and the alignment
      // around it are wider than the plain display and its widest tag, so a pad taken from
      // those set it past the container, where the display show rule scaled it into a box
      // that never breaks across pages (case 20261216-tall-display).
      let natural = measure(tagged(lead(_ => 0pt), 0pt)).width
      let numbers = natural - calc.max(..lines.map(line => measure(line).width))
      // A formula stands in the middle of the line, or as near to it as its number leaves it room, or as far in as
      // the document sets its displays.
      let place(line) = {
        let width = measure(line).width
        let middle = if indent == none { (size.width - width) / 2 } else { indent }
        calc.max(0pt, calc.min(middle, size.width - numbers - gap - width))
      }
      let room = size.width - measure(tagged(lead(place), 0pt)).width
      // Too wide for its numbers a gap apart: set a gap apart, the display show rule fits it to the container.
      if room >= gap - 0.001pt { tagged(lead(place), room) } else { tagged(lead(_ => 0pt), gap) }
    })
  }
}
#let ltd-spread(pairs, plain, laid, flush: false, left: false, indent: none) = context {
  if not ltd-tag-below.get() { laid(0pt, 0pt, 0pt) } else {
    layout(size => {
      let width = measure(plain).width
      let numbers = measure(laid(0pt, 0pt, 0pt)).width - width
      let numbered = numbers > 0.01pt
      let gap = if numbered and left { 0.5em.to-absolute() } else if numbered { measure([m]).width } else { 0pt }
      let free = size.width - width
      let beside = if numbered { free - numbers - gap } else { free }
      let behind = if left and numbered { numbers + gap } else { 0pt }
      let (lead, room) = if behind > 0pt {
        let even = if flush { 0pt } else if indent != none { indent } else { free / (pairs + 1) }
        let first = calc.max(even, behind)
        (first, (free - first) / if flush { pairs - 1 } else { pairs })
      } else if flush { (0pt, beside / (pairs - 1)) } else if indent != none { (indent, (beside - indent) / pairs) } else {
        let even = calc.min(free / (pairs + 1), beside / pairs)
        (even, even)
      }
      if room < 10pt and behind > 0pt { (lead, room) = (behind, 10pt) } else if room < 10pt { (lead, room) = (calc.max(0pt, calc.min(free / 2, beside) - 10pt * (pairs - 1)), 10pt) }
      if not numbered { laid(0pt, room, 0pt) } else if left {
        laid(lead - numbers, room, calc.max(0pt, size.width - measure(laid(lead - numbers, room, 0pt)).width))
      } else {
        laid(lead, room, calc.max(gap, size.width - measure(laid(lead, room, 0pt)).width))
      }
    })
  }
}
#show figure.where(kind: "ltd-bibitem"): set block(breakable: true)
#set par(leading: 6.42pt, spacing: 6.42pt, first-line-indent: 16.94pt)
#show figure.where(kind: image): set figure(supplement: [Figure])
#show figure.where(kind: image): set figure.caption(separator: [: ])
#show figure.where(kind: table): set figure(supplement: [Table])
#show figure.where(kind: table): set figure.caption(separator: [: ])
#let ltd-noted(it) = if it.func() == h { it.amount == 0pt and it.at("weak", default: false) } else if it.has("children") { it.children.any(ltd-noted) } else if it.has("child") { ltd-noted(it.child) } else if it.has("body") { type(it.body) == content and ltd-noted(it.body) } else { false }
#let ltd-calls = counter("ltd-calls")
#show par: it => if ltd-noted(it.body) {
  ltd-calls.step()
  context {
    let own = ltd-calls.get()
    let apart(entry) = entry.note.location().page() != entry.location().page() and ltd-calls.at(entry.note.location()) == own
    if query(<ltd-loose>).any(mark => mark.value == own) or query(footnote.entry).any(apart) {
      [#metadata(own) <ltd-loose>]
      set text(costs: (widow: 0%, orphan: 0%))
      it
    } else { it }
  }
} else { it }
#let ltd-heading-ref(el) = { let n = counter(heading).at(el.location()); let segment = ltd-segment.at(el.location()); if n.len() == 1 and segment == "arabic" { numbering("1", n.at(0)) } else { let shown = numbering(el.numbering, ..n); if type(shown) == str { shown.trim(regex("[.:]"), at: end).trim("Appendix ", at: start) } else { shown } } }
#show ref: it => if it.element != none and it.element.func() == heading and it.element.numbering != none {
  link(it.element.location(), if it.supplement in (none, auto) { ltd-heading-ref(it.element) } else [#it.supplement #ltd-heading-ref(it.element)])
} else { it }
#let ltd-probe(name) = if sys.inputs.at("ltd-probe", default: none) != none {
  context {
    let el = query(label(name)).first()
    let shown = if el.func() == heading and el.numbering != none { ltd-heading-ref(el) } else {
      let ctr = if el.func() == math.equation { counter(math.equation) } else if el.func() == figure { counter(figure.where(kind: el.kind)) } else if el.func() == footnote { counter(footnote) } else { none }
      if ctr == none or el.numbering == none { none } else { numbering(el.numbering, ..ctr.at(el.location())) }
    }
    [#metadata((label: name, number: shown))<ltd-number>]
  }
}

#align(center, block(above: ltd-room, below: 20pt, text(size: 17pt, strong[Finding a Heavy Coin])))

#align(center)[An Example Author#footnote(numbering: _ => "∗")[This note was written as an example for reLaTeX.]]

#align(center)[University of Somewhere]

#align(center)[January 2027]

#block(width: 100%, inset: (x: 2em))[#set text(size: 10pt)
#align(center)[#strong[Abstract]]

One of $n$ coins is heavier than the others. We show that $ceil.l log_3 thin n ceil.r$ weighings on a balance find it, and that no method needs fewer in the worst case.
]

#set heading(numbering: "1")
#ltd-segment.update("arabic")
= The puzzle <sec:puzzle>

We have $n >= 1$ coins that look alike. One of them is heavy, and the others weigh the same. A #emph[weighing] puts two sets of equally many coins on the two pans of a balance, and has one of three answers: left, right, or even. How many weighings find the heavy coin?#counter(footnote).update(0)#footnote[With a coin that may also be light, the puzzle is harder; see [@dyson].] Figure @fig:tree shows the answer for nine coins, and Table @tab:few the answer for a few more.

#show figure.where(kind: image): set figure(numbering: "1")
#figure(
  [#align(center)[#image("figs/fig-1.pdf", width: 326.0pt, alt: "A tree of two weighings for nine coins. The root weighs coins 1, 2, 3 against 4, 5, 6. Its three branches, left, even and right, each lead to a weighing of one coin against another, and each of these has three branches to single coins: nine leaves, one for each coin.")]],
  caption: [Two weighings are enough for nine coins.],
  kind: image,
) <fig:tree>

#show figure.where(kind: table): set figure(numbering: "1")
#figure(
  [#align(center)[#block(breakable: false)[#table( columns: 3, align: (right, right, right,), stroke: none, inset: (left: 6pt, right: 6pt, top: 0pt, bottom: 0pt), table.hline(start: 0, end: 3, stroke: 0.88pt), table.cell(inset: (left: 6pt, right: 6pt, top: 3.07pt, bottom: 1.89pt))[#set text(top-edge: 9.53pt, bottom-edge: -4.08pt); #set par(leading: 0pt); Coins $n$], table.cell(inset: (left: 6pt, right: 6pt, top: 3.07pt, bottom: 1.89pt))[#set text(top-edge: 9.53pt, bottom-edge: -4.08pt); #set par(leading: 0pt); Weighings], table.cell(inset: (left: 6pt, right: 6pt, top: 3.07pt, bottom: 1.89pt))[#set text(top-edge: 9.53pt, bottom-edge: -4.08pt); #set par(leading: 0pt); Answers $3^k$], table.hline(y: 1, start: 0, end: 3, stroke: 0.55pt), table.cell(inset: (left: 6pt, right: 6pt, top: 3.07pt, bottom: 0pt))[#set text(top-edge: 9.52pt, bottom-edge: -4.08pt); #set par(leading: 0pt); 3], table.cell(inset: (left: 6pt, right: 6pt, top: 3.07pt, bottom: 0pt))[#set text(top-edge: 9.52pt, bottom-edge: -4.08pt); #set par(leading: 0pt); 1], table.cell(inset: (left: 6pt, right: 6pt, top: 3.07pt, bottom: 0pt))[#set text(top-edge: 9.52pt, bottom-edge: -4.08pt); #set par(leading: 0pt); 3], [#set text(top-edge: 9.52pt, bottom-edge: -4.08pt); #set par(leading: 0pt); 9], [#set text(top-edge: 9.52pt, bottom-edge: -4.08pt); #set par(leading: 0pt); 2], [#set text(top-edge: 9.52pt, bottom-edge: -4.08pt); #set par(leading: 0pt); 9], [#set text(top-edge: 9.52pt, bottom-edge: -4.08pt); #set par(leading: 0pt); 27], [#set text(top-edge: 9.52pt, bottom-edge: -4.08pt); #set par(leading: 0pt); 3], [#set text(top-edge: 9.52pt, bottom-edge: -4.08pt); #set par(leading: 0pt); 27], table.cell(inset: (left: 6pt, right: 6pt, top: 0pt, bottom: 1.89pt))[#set text(top-edge: 9.52pt, bottom-edge: -4.08pt); #set par(leading: 0pt); 100], table.cell(inset: (left: 6pt, right: 6pt, top: 0pt, bottom: 1.89pt))[#set text(top-edge: 9.52pt, bottom-edge: -4.08pt); #set par(leading: 0pt); 5], table.cell(inset: (left: 6pt, right: 6pt, top: 0pt, bottom: 1.89pt))[#set text(top-edge: 9.52pt, bottom-edge: -4.08pt); #set par(leading: 0pt); 243], table.hline(y: 5, start: 0, end: 3, stroke: 0.88pt), )]]],
  caption: figure.caption(position: top)[Coins and weighings],
  kind: table,
) <tab:few>

= The answer

#let theorem = ltd-theorem("ltd-thm-333794", [Theorem], numbering: "1", body-style: it => it)
#theorem[#emph[The heavy coin among] $n$ #emph[coins is found with] $ceil.l log_3 thin n ceil.r$ #emph[weighings, and no method is always faster.]] <thm:main>

#proof[Let $W ( n )$ be the number of weighings Algorithm @alg:find makes in the worst case. It keeps at most $ceil.l n \/ 3 ceil.r$ coins after each weighing, so

#block(breakable: false, width: 100%, spacing: ltd-room)[#ltd-aligned-tags(("(1)", "(2)",), math.equation(block: true, numbering: none, $ W ( n ) & <= 1 + W stretch(\(, size: #1.2em) ceil.l n \/ 3 ceil.r stretch(\), size: #1.2em) , #h(21.818pt) W ( 1 ) = 0 , \
  W ( n ) & <= ceil.l log_3 thin n ceil.r . $), (lead, pad) => [$ #h(lead) W ( n ) & <= 1 + W stretch(\(, size: #1.2em) ceil.l n \/ 3 ceil.r stretch(\), size: #1.2em) , #h(21.818pt) W ( 1 ) = 0 , & #h(pad) "(1)" \
  #h(lead) W ( n ) & <= ceil.l log_3 thin n ceil.r . & #h(pad) "(2)" $ <ltd-aligned>])]
#metadata(none) <eq:step> #metadata(none) <eq:bound>

#block(sticky: true)[For the lower bound, $k$ weighings have at most $3^k$ different sequences of answers. Each coin needs one of its own, so $3^k >= n$, which is]

$ k >= log_3 thin n = frac(ln thin n, ln thin 3) . $ <ltd-nonumber>

As $k$ is a whole number, $k >= ceil.l log_3 thin n ceil.r$.]

#counter(figure.where(kind: image)).update(0)
#figure(
  align(left)[#line(length: 100%, stroke: 0.8pt)
#strong[Algorithm 1] Find the heavy coin in a set $S$
#line(length: 100%, stroke: 0.4pt)
#context block(above: par.leading, below: par.leading, inset: (left: 4.63pt))[#set par(hanging-indent: 12.68pt, first-line-indent: 0pt)
#parbreak()#box(width: 12.68pt)[1:~]#strong[while] $|S| > 1$ #strong[do]]
#context block(above: par.leading, below: par.leading, inset: (left: 4.63pt))[#set par(hanging-indent: 29.1pt, first-line-indent: 0pt)
#parbreak()#box(width: 29.1pt)[2:~]split $S$ into $A$, $B$, $C$ with $|A| =|B|$ and $class("normal", stretch(|, size: #1.2em))|A| -|C|class("normal", stretch(|, size: #1.2em)) <= 1$]
#context block(above: par.leading, below: par.leading, inset: (left: 4.63pt))[#set par(hanging-indent: 29.1pt, first-line-indent: 0pt)
#parbreak()#box(width: 29.1pt)[3:~]#strong[if] $"weigh" ( A , B ) = "left"$ #strong[then]]
#context block(above: par.leading, below: par.leading, inset: (left: 4.63pt))[#set par(hanging-indent: 45.52pt, first-line-indent: 0pt)
#parbreak()#box(width: 45.52pt)[4:~]$S <- A$]
#context block(above: par.leading, below: par.leading, inset: (left: 4.63pt))[#set par(hanging-indent: 29.1pt, first-line-indent: 0pt)
#parbreak()#box(width: 29.1pt)[5:~]#strong[else] #strong[if] $"weigh" ( A , B ) = "right"$ #strong[then]]
#context block(above: par.leading, below: par.leading, inset: (left: 4.63pt))[#set par(hanging-indent: 45.52pt, first-line-indent: 0pt)
#parbreak()#box(width: 45.52pt)[6:~]$S <- B$]
#context block(above: par.leading, below: par.leading, inset: (left: 4.63pt))[#set par(hanging-indent: 29.1pt, first-line-indent: 0pt)
#parbreak()#box(width: 29.1pt)[7:~]#strong[else]]
#context block(above: par.leading, below: par.leading, inset: (left: 4.63pt))[#set par(hanging-indent: 45.52pt, first-line-indent: 0pt)
#parbreak()#box(width: 45.52pt)[8:~]$S <- C$]
#context block(above: par.leading, below: par.leading, inset: (left: 4.63pt))[#set par(hanging-indent: 29.1pt, first-line-indent: 0pt)
#parbreak()#box(width: 29.1pt)[9:~]#strong[end] #strong[if]]
#context block(above: par.leading, below: par.leading, inset: (left: 0pt))[#set par(hanging-indent: 17.3pt, first-line-indent: 0pt)
#parbreak()#box(width: 17.3pt)[10:~]#strong[end] #strong[while]]
#context block(above: par.leading, below: par.leading, inset: (left: 0pt))[#set par(hanging-indent: 17.3pt, first-line-indent: 0pt)
#parbreak()#box(width: 17.3pt)[11:~]#strong[return] the coin in $S$]
#line(length: 100%, stroke: 0.4pt)],
  kind: image, supplement: [Algorithm],
) <alg:find>

= Two remarks

#enum(numbering: "1.", start: 1, [The average number of weighings is not smaller by much: by (#link(<eq:bound>)[2]) it lies between $log_3 thin n$ and $log_3 thin n + 1$.], [With $n$ coins of which each is heavy with probability $p_i$, the same argument gives the entropy $H = - sum_(i = 1)^n p_i thin log_3 thin p_i$ as a lower bound; see Section @sec:puzzle for the rules and [@shannon] for the reason.])

#heading(level: 1, numbering: none)[References]

#bibitem("1")[F. J. Dyson. The problem of the pennies. #emph[The Mathematical Gazette], 30(291):231–234, 1946.] <dyson>

#bibitem("2")[C. E. Shannon. A mathematical theory of communication. #emph[Bell System Technical Journal], 27(3):379–423, 1948.] <shannon>
