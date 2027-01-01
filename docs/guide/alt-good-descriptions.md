# What makes a good description of a mathematical figure

The description replaces the figure for someone who cannot see it. Ask: *what does the reader
need from this figure to follow the argument?* Then say that, briefly.

1. **Purpose first.** Say what the figure shows *for the text*: "The construction in the proof
   of Lemma 3: the segment pq is shortcut by the dashed path through r." not "Points and lines."
2. **Short.** One sentence of at most 150 characters says what the picture is; if that is not enough, a long description of
   one to three sentences adds the rest. Screen-reader users hear every word; a longer text belongs in the paper itself (a paragraph, or a table of the data behind a plot).
3. **Don't repeat the caption.** The reader hears the caption too; add what only the picture
   holds.
4. **Speakable notation.** Write math as you would read it aloud, with the paper's own names:
   "the disk of radius r around p", "the graph of f(x) = x squared over the interval from 0 to
   1", "the triangle with vertices a, b, c". No LaTeX: `$\mathcal{D}_r(p)$` is read out
   character by character.
5. **Structure, not pixels.** For diagrams, say what is connected to what and what is marked:
   "A path of four vertices; the middle edge is drawn bold." Colours only if the text uses them,
   and then also say which element they mark.
6. **Plots and charts:** the axes (with units), the shape or trend, and any value the text relies
   on: "Running time against n on log-log axes: both algorithms grow linearly, the new one about
   ten times lower throughout."
7. **Don't start with "Image of" or "Figure showing"**: the reader already knows it is a figure.
8. **Don't guess.** If the figure only illustrates something the text states in full, say so
   briefly ("An illustration of the definition above."). A purely decorative image needs no
   description: mark it `artifact` in the source, or `decorative = true` in the file.

Models are good at describing what they see and bad at knowing what matters, and they misread
small labels and subscripts: check every symbol in a draft against the figure.

## What the drafting prompt asks of the model

The prompt (`relatex-alt-13`) asks for a one-sentence alternative of up to 150 characters naming
the picture and its main content. After a blank line, it asks for a short description of up to
40 words in complete sentences. That text adds to the alternative and opens with something in the
picture. The prompt rules out openings such as “Shows…”, “Illustrates…”, “This figure…”, purpose
clauses and imperatives. If the reader needs more, a `Details:` paragraph can add up to 150 words.

For plots, the prompt asks for quantities, the first and last tick labels, and the trend. Give a
value only where the picture prints it or a curve clearly meets a labelled tick. Tick labels
establish whether an axis is logarithmic. They need not be the limits of the data. For diagrams,
count the parts and describe joins only where a line or arrow is drawn. Say parts are parallel,
aligned or in sequence only where the drawn lines show this. State orientation only when certain.

Use the figure's printed labels and symbols, such as `T*`, and describe only the panel shown.
Name its panel only when the input identifies it. Use the caption and surrounding text for names
or purpose the picture does not supply. Leave unsupported conclusions out and call unnamed parts
“unlabeled” where needed. Describe the picture without retelling its caption. Use the geometry for
counts and printed labels, including labels from Ipe. Check OCR against the picture. Leave raw
coordinates, radii, widths and opacities out. Recheck counts, arrow directions, labels and the
matches between series and legend entries before answering.

If the answer exceeds 200 characters of alternative, 60 words of long description or 200 words of
details, reLaTeX asks once more with a note to shorten it. It keeps an over-limit draft whole and
reports `alt.too_long`. To read the prompt, point `alt_text.command` at a script that copies its
standard input to a file and prints nothing. The command then produces no draft.

Drafting itself is described in [Drafting with a model](alt-drafting.md); review in [Reviewing and accepting](alt-review.md).
