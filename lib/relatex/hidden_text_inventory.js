(() => {
  // The words of the document that no reader sees, one row per way of hiding them: with a style that takes them from the page
  // and from the screen reader too, or one that leaves them to be heard alone though no attribute or clip says that they are
  // meant so. What the page declares hidden (aria-hidden, hidden, a clip of one pixel for the screen reader, the room of
  // a \\phantom in a formula) is not judged here. No clip may hold a part of the document, though: a clip of the whole page left it
  // empty, and every check passed. Nor may the page print words of its own among the document's: a digit before the text of a
  // paragraph changed its number, and the checks read the marked parts alone.
  const DECLARED = '[aria-hidden="true" i], [hidden], [inert], annotation, annotation-xml, mphantom, script, style, template, title, desc';
  const PARTS = '[data-block], [data-kind], [data-cell], math';
  // What the page says besides: the links back, the mark before a note, the level of a program's line, the pages of the source.
  const LABELS = 'a[data-citation-backref], a[data-note-backref], [data-note-label], [data-program-level], aside[data-document-page-total]';
  const UNSEEN = '[hidden], [inert], script, style, template, title, desc';
  const found = new Map(), ways = new Map(), strange = [];
  const clipped = style => /^inset\(50%/.test(style.clipPath) || /^rect\((0|1)px,? (0|1)px,? (0|1)px,? (0|1)px\)$/.test(style.clip);
  // How an element hides what it holds: '' for one that does not, null where all below it is meant for the screen reader.
  const way = element => {
    if (!element) return '';
    if (ways.has(element)) return ways.get(element);
    const style = getComputedStyle(element), around = way(element.parentElement);
    const own = style.display === 'none' ? 'display: none' : parseFloat(style.opacity) < 0.05 ? 'opacity: 0' : '';
    const cut = style.clipPath !== 'none' || clipped(style);
    const all = cut && (element.matches(PARTS) || element.querySelector(PARTS)) ? 'a clip' : around === null || clipped(style) ? null : around || own;
    ways.set(element, all);
    return all;
  };
  // The large first letter of a paragraph is seen as the drawing in front of its box: that very letter, floating, in a colour, a size and
  // a box that show it. The letter of the text then stands in the line without size, for the screen reader and for copying.
  const drawnInFront = (element, words) => {
    const box = element.parentElement, front = getComputedStyle(box, '::before');
    return Array.from(words).length <= 2 && box.textContent === words && way(box) === '' && getComputedStyle(box).visibility === 'visible' &&
      [`"${words}"`, `"${words}" / ""`].includes(front.content) && front.float === 'left' && front.visibility === 'visible' &&
      parseFloat(front.opacity) >= 0.05 && parseFloat(front.fontSize) >= 8 && !/^(transparent|rgba\(.*, 0\))$/.test(front.color);
  };
  // A diagram that TeX draws with characters: the picture is in front of its box in the formula, seen, in the middle of the box and
  // about as large (a formula is set larger than in print, a picture is not), and the characters below stay for the reader of the
  // formula. Nothing else is hidden behind a picture.
  const pictureInFront = element => {
    let box = element;
    while (box && getComputedStyle(box).visibility !== 'visible') box = box.parentElement;
    const name = box && box.localName === 'mpadded' ? getComputedStyle(box).anchorName : 'none';
    if (!name || name === 'none' || way(box) !== '') return false;
    const own = box.getBoundingClientRect();
    return [...document.querySelectorAll('main [data-kind="image"]')].some(image => {
      const style = getComputedStyle(image), front = image.getBoundingClientRect();
      return style.positionAnchor === name && style.visibility === 'visible' && way(image) === '' &&
        Math.abs(front.left + front.right - own.left - own.right) <= 4 && Math.abs(front.top + front.bottom - own.top - own.bottom) <= 4 &&
        front.width >= 0.75 * own.width && front.height >= 0.75 * own.height;
    });
  };
  const tell = (hidden, words, element) => {
    const row = found.get(hidden) || {way: hidden, count: 0, text: [...words].slice(0, 60).join(''), id: element.closest('[id]')?.id};
    row.count += 1;
    found.set(hidden, row);
  };
  const text = document.createTreeWalker(document.querySelector('main'), NodeFilter.SHOW_TEXT);
  while (text.nextNode()) {
    const element = text.currentNode.parentElement, words = text.currentNode.data.trim();
    if (words === '') continue;
    if (!element.closest(`[data-kind], math, svg, ${LABELS}, ${UNSEEN}`)) strange.push({text: [...words].slice(0, 60).join(''), id: element.closest('[id]')?.id});
    if (element.closest(DECLARED)) continue;
    const around = way(element), style = getComputedStyle(element);
    if (around === null) continue;
    const hidden = around || (style.visibility !== 'visible' ? 'visibility: hidden' : parseFloat(style.fontSize) < 1 ? 'font-size: 0' : '');
    if (!hidden || (hidden === 'font-size: 0' && drawnInFront(element, words))) continue;
    if (hidden === 'visibility: hidden' && pictureInFront(element)) continue;
    tell(hidden, words, element);
  }
  return {hidden: [...found.values()], strange};
})()
