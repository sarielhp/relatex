package html

// noteSpace stands behind the mark of a note: without it a screen reader said the mark and the first word as one, "1Physics",
// "BOptical" (papers/0141). It takes no room, so the note looks as it did.
const noteSpace = `<span data-note-space> </span>`

// raisedMarkCSS puts a space behind the raised mark a paragraph opens with, the number of a reference "²⁷H. A. Haus" or of an affiliation
// "¹Department of Physics": without it a screen reader said the mark and the word as one, "27H.", "1Department" (papers6/0811, papers/0141).
// It takes no room, so the paragraph looks as it did.
const raisedMarkCSS = `p > [data-script="super"]:first-child:not(:last-child)::after { content: " "; font-size: 0; white-space: pre; }
`

// noteCSS flows a footnote's (or endnote's) mark, text and return arrow together without altering
// DOM order, accessible names, ids, or block inventories:
//   - Unstyled call marks (e.g. math-set symbols like ∗, †, ⋆ that carry no data-text-style) are
//     sized as superscripts (.7em) rather than full body size, while styled marks keep their exact
//     TeX size.
//   - Inside aside[data-note], [data-note-labels] stands small and raised directly before the
//     first paragraph, and [data-note-backlinks] follows the last paragraph on the same line.
//   - Empty label or backlink wrappers take no space; notes starting or ending with a list,
//     display, code block or aligned paragraph leave those blocks untouched.
//   - In an exactly two-paragraph note, the first paragraph stays a block with the label floated
//     at its inline start so the two paragraphs stay separated (and keep distinct blocks for text
//     verification) while the mark still aligns with line 1 and the return arrow flows after
//     paragraph 2.
const noteCSS = `a[data-kind="note_reference"]:not([data-text-style]) { font-size: .7em; }
aside[data-note] { margin: .75rem 0; }
aside[data-note] > [data-note-labels]:empty, aside[data-note] > [data-note-backlinks]:empty { display: none; }
aside[data-note] > [data-note-labels] { display: inline; margin-inline-end: .15rem; }
[data-note-label] { vertical-align: .3rem; line-height: 0; }
[data-note-label]:not(:has(> span)) { font-size: .6rem; }
[data-note-space] { font-size: 0; white-space: pre; }
[data-note-space] + [data-note-label] { margin-inline-start: .25em; }
aside[data-note] > [data-note-backlinks] { display: inline; }
aside[data-note] > p:not([data-align]) + [data-note-backlinks] { margin-inline-start: .2em; }
aside[data-note] > p { margin: .75rem 0; }
aside[data-note] > [data-note-labels] + p:not([data-align]), aside[data-note] > p:not([data-align]):has(+ [data-note-backlinks]) { display: inline; }
aside[data-note] > [data-note-labels] + p[data-frame^="box"]:not([data-align]), aside[data-note] > p[data-frame^="box"]:not([data-align]):has(+ [data-note-backlinks]) { display: inline-block; vertical-align: middle; }
aside[data-note]:has(> [data-note-labels] + p:not([data-align]) + p:not([data-align]) + [data-note-backlinks]) > [data-note-labels]:not(:empty) { float: inline-start; }
aside[data-note]:has(> [data-note-labels] + p:not([data-align]) + p:not([data-align]) + [data-note-backlinks]) > [data-note-labels] + p:not([data-align]) { display: block; margin: 0 0 .75rem; }
`
