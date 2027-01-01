package typstsource

// spreadHelper sets the pairs of columns of an align with equal room at its sides and between them, and those of a
// flalign with all of it between them, as amsmath does: at least 10pt (\minalignsep), and the number a gap away. With the numbers at the left
// the first pair stands at least half an em behind them, and the others share what is left.
const spreadHelper = `#let ltd-spread(pairs, plain, laid, flush: false, left: false, indent: none) = context {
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
}`
