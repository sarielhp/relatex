# What is new

The newest changes first, in words for users. Every release with its files is on [GitHub](https://github.com/sarielhp/relatex/releases).
[How to update](guide/update-remove.md).

## 0.3.129

*For everybody who has an older version: update. This release repairs faults that could stop a conversion or lose work.*

**Repaired**

- The second `--accessible` conversion of a document stopped with “_scratch exists … and relatex did not write it”. This happened on every computer with
  a browser of its own.
- In two rare situations relatex could delete files of the author's in the output directory. `relatex bibclean --report refs.bib` wrote its report over
  the bibliography. Saving a review in `relatex-ui` dropped earlier decisions.
- A bibliography named in an `\include`d file was never built. LaTeX runs longer than five minutes were stopped.
- `relatex verify` did not work with the MuPDF of Ubuntu 24.04.

**Accessibility**

- Names, addresses and e-mails of authors are recognised in many more document classes, so that the page, the EPUB and the PDF carry the right ones.
- Many formulas are read better: marks under letters, norms, limits of named operators, accents, formulas in boxes, proof trees.
- A figure or table right behind a proof is no longer inside the proof's box, and is no longer read before the proof ends.
- Notes of tables and of small pages, quotations, and labels under pictures are marked as what they are.
- One description can stand for a whole figure of many pictures.
- Your own macros that take a description as an argument can be [named in the settings](guide/configuration.md#description_macros).

**New**

- `relatex verify` compares the finished web page with the PDF: its words, pictures, links and formulas.
- `relatex-ui`, which leads through the work in a browser window, is part of the release files.
- relatex can [stop itself](guide/configuration.md#overload_stop) when the computer is overloaded.
- A model can [draft the meaning of ambiguous formula parts](guide/command-reference.md) for your review.
- Typst: author-year citations, chapter bibliographies, coloured boxes and frames, tables turned sideways, proof trees.
- This site: an example to look at, pages for readers, a search.

## 0.3.64

- Accessible reading: landmarks, page numbers, named theorems and proofs, a keyboard path through the previews.
- Reviewing figure descriptions on one page, with `relatex alt rank` to find the ones that need attention first.
- [Seventeen models compared](guide/alt-models.md) for drafting descriptions.

## Before

Versions 0.3.2 and 0.3.3, December 2026, were the first public ones.
