# Reading the result

This page is for the people who read what reLaTeX makes: students, colleagues, referees. It says which file to open, and how to move
through it with the keyboard and a screen reader. Nothing has to be installed to read the web page.

## Which file should I open?

| You have | Open it with | Good for |
|---|---|---|
| `html/index.html`, or a link to a web page | any current browser: Firefox, Chrome, Edge, Safari | Most people. Also the best choice with a screen reader. |
| a file ending in `.epub` | an e-book program, such as [Thorium Reader](https://thorium.edrlab.org/) or Apple Books | Reading offline, on a phone or tablet, with your own text size and place marks. |
| a file ending in `-tagged.pdf` | a PDF program | When you need the printed pages, for instance to follow somebody who says “page 7”. |

All three have the same words, formulas and figures in the same order. If one is hard to use, take another.

Keep the folder `html` whole when you copy it: the page needs the pictures and fonts beside it.

## What is on the page

- A line at the top says that it is a reading copy and how it was checked. A link **Contents** leads to the list of sections, which stands
  at the end of the page.
- The button **Dark theme** switches the colours. The page remembers it. If your computer already uses a dark theme, the page starts dark.
- A number such as “Figure 2” or “[7]” in the text is a link to the thing it names. An arrow ↩ behind a footnote or a reference leads back
  to where you were. With a mouse, resting on such a link shows the formula or the figure in a small window.
- The text fits any window. Make the letters larger with Ctrl and + (Command and + on a Mac).
- In a book every chapter is a page of its own, and `index.html` is the table of contents.

## Moving with a screen reader

The keys below are for NVDA and JAWS in a browser, in browse mode. In VoiceOver, use the rotor for the same kinds of things.

| To go to | Key | What you hear |
|---|---|---|
| the next heading | H, or 2 and 3 for sections and subsections | “1 The puzzle, heading level 2” |
| the next formula | the arrow keys; the formula is part of the sentence | the formula, spoken by the reader's own math voice |
| the next figure | G | the description its author wrote, then the caption |
| the next table | T; then Ctrl, Alt and an arrow to move between cells | the cell with its column heading |
| the next link | K | what it names |
| a theorem or a proof | arrow keys | “Theorem 1, group” at the start and the end of the group, so you know where it stops. A proof ends with “End of proof”. |
| the contents, the main text | D | the parts of the page |

**Page numbers.** You will hear “Page 2” in the middle of the text. That is where the printed page 2 begins, so that you can find a place
somebody names by its page. It is not seen on the screen.

**Equation numbers.** A numbered equation is a group named “Equation (2)”.

**Footnotes** stand at the end of the page. Enter on the note's number leads there; the link “Back to the reference for footnote 1” leads back.

**Quotations of other languages** switch the voice, if the author marked them and your reader has that voice.

## Moving through a long formula

A formula can be read as a whole or walked through piece by piece: first its left side, then the fraction on the right, then only its numerator.

- **NVDA:** move to the formula and press NVDA+Alt+M. Then the arrow keys: down goes into a part, up comes out, left and right go to the
  next part. Escape leaves. NVDA has done this by itself since version 2026.1; older versions need the add-on MathCAT.
- **JAWS:** press Enter on the formula. This opens the Math Viewer; move with the arrow keys; Escape leaves.
- **VoiceOver on a Mac:** move to the formula and interact with it: VO, Shift and the down arrow. VO, Shift and the up arrow leaves.
- **VoiceOver on an iPhone or iPad:** double-tap the formula, then swipe left and right.

If you hear nothing where a formula should be, or only single letters, see [When formulas are silent](reading-formulas.md).

## Something is wrong

First decide whose it is:

- **A figure without a description, a description that does not say enough, a wrong word:** tell the author of the document, or the person who
  gave you the file. Only they can change it.
- **Words in the wrong order, a formula read wrongly, a place where you get stuck:** tell them too, because they can convert it again; and please
  [report it to reLaTeX](https://github.com/sarielhp/relatex/issues), with the name of your reader and browser, and the sentence before the place.

If you need the material in another form for a course, your school's office for accessibility services is the right place to ask. You do not
have to wait until a program is repaired.
