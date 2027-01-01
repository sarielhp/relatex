(() => {
  // The signs of the page's formulas where the browser paints them: the ink of each letter, number and operator, measured
  // with the font the browser takes for it.
  const pen = document.createElement('canvas').getContext('2d'), measured = new Map();
  const EM = 1000, INVISIBLE = /^[\s\u00a0\u00ad\u200b\u2061-\u2064\ufeff]*$/u;
  // The braces, brackets and arcs over or under a formula: where in its box the browser paints one is not known.
  const LYING = /[\u23b4\u23b5\u23dc-\u23e1]/u;
  const measure = (font, caps, size, text) => {
    const key = [font, caps, size, text].join('\n');
    if (!measured.has(key)) {
      pen.font = font.replace('SIZE', size + 'px');
      pen.fontVariantCaps = caps;
      measured.set(key, pen.measureText(text));
    }
    return measured.get(key);
  };
  const ink = (style, text, line) => {
    const size = parseFloat(style.fontSize), font = `${style.fontStyle} ${style.fontWeight} SIZE ${style.fontFamily}`,
          caps = style.fontVariantCaps;
    const glyphs = measure(font, caps, EM, text), scale = size / EM, base = line.top + measure(font, caps, size, 'x').fontBoundingBoxAscent;
    return {left: line.left - glyphs.actualBoundingBoxLeft * scale, right: line.left + glyphs.actualBoundingBoxRight * scale,
            top: base - glyphs.actualBoundingBoxAscent * scale, bottom: base + glyphs.actualBoundingBoxDescent * scale, size,
            start: line.left, end: line.left + glyphs.width * scale};
  };
  // An operator that can be stretched is painted in the middle of its box: the browser gives it the box of its widest form.
  // A stretched one is as tall as the box, and at least as wide as the plain sign.
  const centred = (plain, box) => {
    const middle = (box.left + box.right) / 2, half = (plain.right - plain.left) / 2;
    return {...plain, left: middle - half, right: middle + half, start: middle - half, end: middle + half};
  };
  const sign = element => {
    const text = element.textContent.trim(), style = getComputedStyle(element);
    if (INVISIBLE.test(text) || style.visibility !== 'visible') return null;
    const range = document.createRange();
    range.selectNodeContents(element);
    const line = range.getBoundingClientRect(), box = element.getBoundingClientRect();
    if (line.width === 0) return null;
    const plain = ink(style, text, line);
    if (element.localName !== 'mo') return {element, text, ...plain};
    // A line over or under a part is painted in its own thin box, right beside the part, wherever the letter _ or ‾ would stand.
    if (/^[\u203e\u00af_]$/u.test(text) && element.getAttribute('stretchy') === 'true' && /^(munder|mover)$/.test(element.parentElement.localName)) {
      return {element, text, ...plain, top: box.top, bottom: box.bottom};
    }
    const grown = box.height > plain.bottom - plain.top + 2.5;
    const placed = grown || box.width > (plain.end - plain.start) * 1.1 ? centred(plain, box) : plain;
    return {element, text, ...placed, ...(grown ? {top: box.top, bottom: box.bottom} : {})};
  };
  // The nearest box that cuts off what stands out of it above or below; none is the page itself.
  const frame = element => {
    for (let box = element.parentElement; box && box !== document.body; box = box.parentElement) {
      if (getComputedStyle(box).overflowY !== 'visible') return box;
    }
    return null;
  };
  // How far a box scrolls up and down, by whatever reaches below it. One that hides what stands out cannot be scrolled: there it
  // is how far something visible is cut off, a printed rule kept invisible in a frame aside.
  const reach = (box, seen) => {
    if (getComputedStyle(box).overflowY !== 'hidden') return box.scrollHeight - box.clientHeight;
    const shown = [...box.querySelectorAll('*')].filter(e => e.getClientRects().length > 0 && getComputedStyle(e).visibility === 'visible');
    return Math.max(0, ...shown.map(e => e.getBoundingClientRect().bottom - seen.bottom));
  };
  const cut = (math, signs) => {
    const box = frame(math), seen = box?.getBoundingClientRect();
    if (!box || signs.length === 0 || seen.width <= 1 || seen.height <= 1) return {};
    return {above: seen.top + box.clientTop - Math.min(...signs.map(s => s.top)),
            below: Math.max(...signs.map(s => s.bottom)) - (seen.bottom - (box.offsetHeight - box.clientHeight - box.clientTop)),
            slides: reach(box, seen)};
  };
  // The width two signs share, in ems, when their ink also shares half the height of the lower one. A slanted letter leans out
  // of the width its font gives it, over the next sign, in print too: the widths count as well.
  const overlap = (one, other) => {
    const width = Math.min(Math.min(one.right, other.right) - Math.max(one.left, other.left),
                           Math.min(one.end, other.end) - Math.max(one.start, other.start));
    const height = Math.min(one.bottom, other.bottom) - Math.max(one.top, other.top);
    const lower = Math.min(one.bottom - one.top, other.bottom - other.top), size = Math.min(one.size, other.size);
    return !LYING.test(one.text + other.text) && height > size / 10 && height > lower / 2 ? width / size : 0;
  };
  // The pieces of a box that the document places at different heights: the lines of cases, of an array, of a paragraph.
  const height = piece => parseFloat(piece.getAttribute('voffset'));
  const onTwoLines = (one, other, common) => {
    const [first, last] = [one, other].map(sign => [...common.children].find(child => child.contains(sign)));
    return Math.abs(height(first) - height(last)) > 2;
  };
  const points = (element, name) => parseFloat(element.getAttribute(name));
  // TeX's distance from a piece of a box to the next one: its width, or how far the next one is placed after it.
  const distance = piece => points(piece, 'width') ||
    (piece.nextElementSibling ? points(piece.nextElementSibling, 'lspace') - (points(piece, 'lspace') || 0) : Infinity);
  // The document sets these over each other: the author's negative space between them, a box without
  // a width (\rlap), a piece whose box, in TeX's numbers, is wider than the distance to the next one, or one it sets back before
  // the place of an earlier one (the circle of \textcircled around its letter).
  const authored = (one, other, common) => {
    const between = [...common.querySelectorAll('mspace, mpadded')].filter(space =>
      space.compareDocumentPosition(one) & Node.DOCUMENT_POSITION_PRECEDING && space.compareDocumentPosition(other) & Node.DOCUMENT_POSITION_FOLLOWING);
    if (between.some(space => points(space, 'width') < 0 || parseFloat(space.style.marginInlineStart) < 0)) return true;
    const pieces = [one, other].map(sign => [...common.children].find(child => child.contains(sign)));
    if (pieces.every(piece => piece?.hasAttribute('voffset')) && points(pieces[1], 'lspace') < points(pieces[0], 'lspace') - 0.05) return true;
    return [one, other].some(sign => {
      for (let box = sign.parentElement; box !== common; box = box.parentElement) {
        if (box.localName !== 'mpadded') continue;
        const width = points(box, 'width'), inner = box.firstElementChild;
        if (width === 0 && !box.hasAttribute('voffset')) return true;
        if (box.hasAttribute('voffset') && inner?.localName === 'mpadded' && points(inner, 'width') > distance(box) + 0.05) return true;
      }
      return false;
    });
  };
  // Accents, limits and scripts on a sign belong where the font puts them.
  const attached = common => {
    if (/^(mover|munder|munderover)$/.test(common.localName)) return true;
    const base = common.firstElementChild;
    return /^(msub|msup|msubsup|mmultiscripts)$/.test(common.localName) && base.localName !== 'mpadded' && !base.querySelector('mpadded');
  };
  // The pairs of signs that stand on each other: on two lines by a fifth of an em, on one line by a tenth.
  const overlaps = signs => {
    const lines = [], beside = [], ordered = [...signs].sort((one, other) => one.left - other.left);
    ordered.forEach((one, index) => {
      for (let next = index + 1; next < ordered.length && ordered[next].left < one.right; next++) {
        const other = ordered[next], width = overlap(one, other);
        if (width <= 0.1) continue;
        const [first, last] = one.element.compareDocumentPosition(other.element) & Node.DOCUMENT_POSITION_FOLLOWING ? [one, other] : [other, one];
        let common = first.element.parentElement;
        while (!common.contains(last.element)) common = common.parentElement;
        const pair = {signs: [first.text, last.text], width};
        if (onTwoLines(first.element, last.element, common)) {
          if (width > 0.2) lines.push(pair);
        } else if (!attached(common) && !authored(first.element, last.element, common)) {
          beside.push(pair);
        }
      }
    });
    return {lines, beside};
  };
  // The letters of the mathematical alphabets in a text font, and no math font after it: a text font has none of them, and the browser
  // takes them from whatever font it finds (decision 227).
  const foreign = signs => signs.filter(sign => /[\u{1d400}-\u{1d7ff}]/u.test(sign.text) &&
    !/(^|[\s,])math$/u.test(getComputedStyle(sign.element).fontFamily)).map(sign => sign.text);
  return [...document.querySelectorAll('main math')].map(math => {
    const signs = [...math.querySelectorAll('mi, mn, mo, mtext, ms')].filter(e => e.children.length === 0).map(sign).filter(Boolean);
    return {id: math.id || math.closest('[id]')?.id, text: math.getAttribute('alttext') || math.textContent, ...cut(math, signs), ...overlaps(signs), foreign: foreign(signs)};
  }).filter(formula => formula.above > 0 || formula.below > 0 || formula.slides > 0 || formula.lines.length > 0 || formula.beside.length > 0 || formula.foreign.length > 0);
})()
