(() => {
  // The formulas of the page as the browser paints them, for the comparison with print (package pageverify): every sign with its ink, its
  // baseline, its size and its style, and every line. The signs come in the order in which TeX sets the parts of a formula: what
  // stands over a part, the part, what stands under it; a raised script before a lowered one.
  const pen = document.createElement('canvas').getContext('2d'), measured = new Map(), graphemes = new Intl.Segmenter('en', {granularity: 'grapheme'});
  const EM = 200, INVISIBLE = /^[\s\u00a0\u00ad\u200b\u2061-\u2064\ufeff\u2000-\u200d\u202f\u205f]*$/u;
  const measure = (style, size, text) => {
    const font = `${style.fontStyle} ${style.fontWeight} ${size}px ${style.fontFamily}`, key = [font, style.fontVariantCaps, text].join('\n');
    if (!measured.has(key)) {
      pen.font = font;
      pen.fontVariantCaps = style.fontVariantCaps;
      measured.set(key, pen.measureText(text));
    }
    return measured.get(key);
  };
  // The ink of a text in ems from the start of its baseline, read from the letters drawn large. measureText is no help: it rounds
  // outwards to a 64th of an em, and counts the marks without ink that a font may have to keep an accent off its letter.
  const sheet = new OffscreenCanvas(1, 1).getContext('2d', {willReadFrequently: true}), inks = new Map();
  const inkOf = (style, text) => {
    const font = `${style.fontStyle} ${style.fontWeight} ${EM}px ${style.fontFamily}`, key = [font, style.fontVariantCaps, text].join('\n');
    if (!inks.has(key)) inks.set(key, drawnInk(style, text, measure(style, EM, text), font));
    return inks.get(key);
  };
  const drawnInk = (style, text, box, font) => {
    const left = Math.ceil(box.actualBoundingBoxLeft) + 3, up = Math.ceil(box.actualBoundingBoxAscent) + 3;
    const width = Math.max(1, left + Math.ceil(box.actualBoundingBoxRight) + 3), height = Math.max(1, up + Math.ceil(box.actualBoundingBoxDescent) + 3);
    Object.assign(sheet.canvas, {width, height});
    sheet.font = font;
    sheet.fontVariantCaps = style.fontVariantCaps;
    sheet.fillText(text, left, up);
    const data = sheet.getImageData(0, 0, width, height).data, seen = [Infinity, Infinity, -Infinity, -Infinity];
    for (let at = 3; at < data.length; at += 4) {
      if (data[at] < 128) continue;
      const column = (at >> 2) % width, row = Math.floor((at >> 2) / width);
      seen[0] = Math.min(seen[0], column); seen[1] = Math.min(seen[1], row);
      seen[2] = Math.max(seen[2], column + 1); seen[3] = Math.max(seen[3], row + 1);
    }
    if (seen[2] < 0) return {left: 0, right: 0, over: 0, under: 0};
    return {left: (seen[0] - left) / EM, right: (seen[2] - left) / EM, over: (up - seen[1]) / EM, under: (seen[3] - up) / EM};
  };
  // The letter the browser takes for a lone letter of an mi: the slanted one of the mathematical alphabets.
  const slanted = text => {
    if (text === 'h') return '\u210e';
    const code = text.codePointAt(0), from = (first, last, start) => code >= first && code <= last ? String.fromCodePoint(start + code - first) : null;
    return from(0x41, 0x5a, 0x1d434) || from(0x61, 0x7a, 0x1d44e) || from(0x391, 0x3a9, 0x1d6e2) || from(0x3b1, 0x3c9, 0x1d6fc) || text;
  };
  const transparent = colour => /^(transparent|rgba\([^)]*,\s*0\))$/.test(colour);
  const seen = style => style.visibility === 'visible' && !transparent(style.color) && style.opacity !== '0';
  const round = value => Math.round(value * 100) / 100;
  const sign = (text, style, box, extra) => ({text, left: round(box.left), right: round(box.right), top: round(box.top), bottom: round(box.bottom),
    line: round(box.line), size: parseFloat(style.fontSize), bold: parseInt(style.fontWeight, 10) >= 600, slanted: style.fontStyle !== 'normal',
    ...(style.fontVariantCaps === 'normal' ? {} : {caps: true}),
    family: style.fontFamily.replace(/["']/g, ''), ...extra});
  // The signs of a token: each letter where its text stands; an operator that is stretched fills its box.
  const token = element => {
    const found = [], walker = document.createTreeWalker(element, NodeFilter.SHOW_TEXT);
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      const style = getComputedStyle(node.parentElement);
      if (!seen(style)) continue;
      for (const {segment, index} of graphemes.segment(node.data)) {
        if (INVISIBLE.test(segment)) continue;
        const range = document.createRange();
        range.setStart(node, index);
        range.setEnd(node, index + segment.length);
        const place = range.getBoundingClientRect();
        if (place.width === 0 && place.height === 0) continue;
        const text = style.textTransform === 'math-auto' && element.textContent.trim() === segment ? slanted(segment) : segment;
        const size = parseFloat(style.fontSize), ink = inkOf(style, text);
        const line = place.top + measure(style, size, 'x').fontBoundingBoxAscent;
        found.push(sign(text, style, {left: place.left + ink.left * size, right: place.left + ink.right * size,
          top: line - ink.over * size, bottom: line + ink.under * size, line}, {start: round(place.left), end: round(place.right)}));
      }
    }
    if (element.localName !== 'mo' || found.length !== 1) return found;
    return [stretched(element, found[0])];
  };
  const stretched = (element, plain) => {
    const box = element.getBoundingClientRect(), width = plain.right - plain.left, middle = (box.left + box.right) / 2;
    const parent = element.parentElement, script = /^(munder|mover|munderover)$/.test(parent.localName) && element !== parent.firstElementChild;
    const tall = box.height > plain.bottom - plain.top + 2.5, wide = box.width > width * 1.1 && element.getAttribute('stretchy') !== 'false';
    // The box of an accent that does not stretch reaches down to the letter: a font may hold it off with a mark without ink.
    if (!tall && !wide || script && element.getAttribute('stretchy') === 'false') return plain;
    // A bracket as high as its letter is no wider than it: what its box has more is room beside it.
    if (!tall && !script && /^[()\[\]{}|]$/.test(plain.char)) return {...plain, left: round(middle - width / 2), right: round(middle + width / 2),
      start: round(middle - (plain.end - plain.start) / 2), end: round(middle + (plain.end - plain.start) / 2)};
    const across = script && wide ? {left: round(box.left), right: round(box.right)} : {left: round(middle - width / 2), right: round(middle + width / 2)};
    return {...plain, start: round(box.left), end: round(box.right), ...across, ...(tall || script ? {top: round(box.top), bottom: round(box.bottom)} : {}), grown: tall, wide: script && wide};
  };
  const line = (kind, left, top, right, bottom) => ({kind, left: round(left), top: round(top), right: round(right), bottom: round(bottom)});
  const length = (text, whole) => (/%$/.test(text) ? parseFloat(text) * whole / 100 : parseFloat(text)) || 0;
  const split = text => text.split(/,(?![^(]*\))/).map(part => part.trim());
  // The lines an element's style paints as grounds of their own, each a gradient of one colour with a place and a size: the sides of a frame.
  const grounds = (style, box) => {
    if (!style.backgroundImage.includes('linear-gradient')) return [];
    const [across, down, sizes] = [style.backgroundPositionX, style.backgroundPositionY, style.backgroundSize].map(split);
    return style.backgroundImage.split(/,\s*(?=linear-gradient)/).flatMap((image, index) => {
      const [width, height] = (sizes[index % sizes.length] + ' auto').split(/\s+(?![^(]*\))/).map((text, side) => length(text, side ? box.height : box.width));
      if (!image.startsWith('linear-gradient') || Math.min(width, height) <= 0 || Math.min(width, height) > 4) return [];
      const left = box.left + from(across[index % across.length], box.width, width), top = box.top + from(down[index % down.length], box.height, height);
      return [line('ground', left, top, left + width, top + height)];
    });
  };
  // How far from the first side of a box a ground begins: `left 3px`, `right 3px`, `40%` or `calc(100% - 3px)`.
  const from = (text, whole, own) => {
    const [, side, rest] = /^(left|top|right|bottom)?\s*(.*)$/.exec(text), calc = /^calc\(([-\d.]+)% ([-+]) ([\d.]+)px\)$/.exec(rest);
    const at = calc ? (whole - own) * calc[1] / 100 + (calc[2] === '-' ? -1 : 1) * calc[3] : length(rest || '0px', whole - own);
    return /right|bottom/.test(side || '') ? whole - own - at : at;
  };
  const SIDES = ['Top', 'Right', 'Bottom', 'Left'];
  // Where the lines of a border of a width stand in it, from its outer edge: a double one is two, each a third of it, from 3 pixels on.
  const strokes = (style, width) => style === 'double' && width >= 3 ? [[0, width / 3], [width * 2 / 3, width]] : [[0, width]];
  // The lines the style of an element draws: its borders, and itself when it is a thin box with a ground.
  const styled = element => {
    const style = getComputedStyle(element);
    if (style.visibility !== 'visible' || style.display === 'none') return [];
    const box = element.getBoundingClientRect(), found = [];
    const width = Object.fromEntries(SIDES.map(side => [side, style[`border${side}Style`] === 'none' || transparent(style[`border${side}Color`]) ? 0 :
      parseFloat(style[`border${side}Width`])]));
    const drawn = {Top: (from, to) => [box.left, box.top + from, box.right, box.top + to], Bottom: (from, to) => [box.left, box.bottom - to, box.right, box.bottom - from],
      Left: (from, to) => [box.left + from, box.top, box.left + to, box.bottom], Right: (from, to) => [box.right - to, box.top, box.right - from, box.bottom]};
    for (const [side, place] of Object.entries(drawn)) {
      if (width[side]) found.push(...strokes(style[`border${side}Style`], width[side]).map(([from, to]) => line('border', ...place(from, to))));
    }
    if (!transparent(style.backgroundColor) && Math.min(box.width, box.height) > 0 && Math.min(box.width, box.height) <= 4) {
      found.push(line('ground', box.left, box.top, box.right, box.bottom));
    }
    // The line under a linked formula is the link's.
    return element.matches('a[data-kind="math"] math') ? found : [...found, ...grounds(style, box)];
  };
  const parts = (found, elements) => elements.filter(Boolean).forEach(element => walk(found, element));
  // Where painted_accents.js found the ink of a fraction's line or of a root; without that, where the parts say it.
  const painted = (element, box) => { const ink = window.relatexPainted?.get(element); return ink ? moved(ink, {left: box.left, top: window.relatexBaseline(element)}) : null; };
  const moved = (ink, base) => ({left: ink.left + base.left, right: ink.right + base.left, top: ink.top + base.top, bottom: ink.bottom + base.top, under: ink.under + base.top});
  const drawnRoot = (found, element) => {
    const [inside, index] = element.localName === 'mroot' ? element.children : [null, null], style = getComputedStyle(element);
    if (index) walk(found, index);
    const box = element.getBoundingClientRect(), first = (inside || element.firstElementChild)?.getBoundingClientRect() || box;
    if (seen(style)) {
      const left = index ? Math.min(index.getBoundingClientRect().right, first.left - 1) : box.left;
      found.signs.push(sign('\u221a', style, {left, right: first.left, top: box.top, bottom: box.bottom, line: box.bottom}, {grown: true}));
      const {top, right, under} = painted(element, box) || {top: box.top, right: box.right, under: box.top + 1};
      found.lines.push(line('root', first.left, top, right, under));
    }
    parts(found, inside ? [inside] : [...element.children]);
  };
  const fraction = (found, element) => {
    const [over, under] = element.children, style = getComputedStyle(element), box = element.getBoundingClientRect();
    walk(found, over);
    if (seen(style) && !/^0+(\.0+)?([a-z%]+)?$/.test(element.getAttribute('linethickness') || '1')) {
      const ink = painted(element, box), middle = (over.getBoundingClientRect().bottom + under.getBoundingClientRect().top) / 2;
      found.lines.push(ink ? line('fraction', ink.left, ink.top, ink.right, ink.bottom) :
        line('fraction', box.left + parseFloat(style.paddingLeft), middle - 0.5, box.right - parseFloat(style.paddingRight), middle + 0.5));
    }
    walk(found, under);
  };
  const scripts = (found, element) => {
    const [base, ...rest] = element.children, at = rest.findIndex(child => child.localName === 'mprescripts');
    const pairs = list => list.flatMap((child, index) => index % 2 ? [] : [list[index + 1], child]);
    const after = at < 0 ? rest : rest.slice(0, at), before = at < 0 ? [] : rest.slice(at + 1);
    parts(found, [...pairs(before), base, ...pairs(after)]);
  };
  const row = (found, element) => {
    const labels = [...element.children].filter(cell => cell.getAttribute('intent') === ':equation-label');
    for (const cell of [...element.children].filter(one => !labels.includes(one))) {
      const first = found.signs.length;
      walk(found, cell);
      if (found.signs[first]) found.signs[first].cell = true;
    }
    const from = found.signs.length;
    parts(found, labels);
    found.signs.slice(from).forEach(one => { one.label = true; });
  };
  const BARS = /^[\u203e\u00af_\u0332\u0305\u2500\u2015]$/u;
  const BRACE = /^[\u23b4\u23b5\u23dc-\u23e1]$/u;
  // An accent that stretches is painted where painted_accents.js found its ink; without that, along the whole part.
  // A brace is painted only within the box of the plain sign unless a shadow makes room for more of it.
  const along = (box, part, base) => part.getAttribute('stretchy') === 'true' ?
    {left: round(Math.min(box.left, base.left)), right: round(Math.max(box.right, base.right))} : {left: round(box.left), right: round(box.right)};
  const attached = (found, element) => {
    const [base, one, two] = element.children, over = element.localName === 'munder' ? null : (two || one), under = element.localName === 'mover' ? null : one;
    for (const part of [over, base, under]) {
      if (!part) continue;
      const from = found.signs.length;
      walk(found, part);
      const own = found.signs.slice(from);
      // An arrow with a label is as long as its ink and stands where it is, whatever its box says.
      const long = part === base && own.length === 1 && window.relatexPainted?.get(part);
      if (long) { const {left, top, right, bottom} = moved(long, part.getBoundingClientRect()); Object.assign(own[0], {left: round(left), top: round(top), right: round(right), bottom: round(bottom)}); }
      if (part === base || own.length !== 1) continue;
      own[0].attached = part === over ? 'over' : 'under';
      const ink = window.relatexPainted?.get(part);
      if (ink === null) {
        found.signs.splice(from);
        continue;
      }
      const box = ink ? moved(ink, base.getBoundingClientRect()) : part.getBoundingClientRect(), wide = ink ? {left: round(box.left), right: round(box.right)} : along(box, part, base.getBoundingClientRect());
      if (part.getAttribute('stretchy') === 'true' && (!BRACE.test(own[0].text) || getComputedStyle(part).boxShadow !== 'none')) Object.assign(own[0], wide, {top: round(box.top), bottom: round(box.bottom)});
      if (BARS.test(own[0].text)) {
        own[0].bar = true;
        own[0].box = ink ? line('bar', wide.left, box.top, wide.right, box.bottom) : line('bar', wide.left, own[0].top, wide.right, own[0].bottom);
      }
    }
  };
  const HANDLERS = {msqrt: drawnRoot, mroot: drawnRoot, mfrac: fraction, mmultiscripts: scripts, mtr: row, munder: attached, mover: attached,
    munderover: attached, msub: (found, e) => parts(found, [...e.children]), msup: (found, e) => parts(found, [...e.children]),
    msubsup: (found, e) => parts(found, [e.children[0], e.children[2], e.children[1]]), semantics: (found, e) => walk(found, e.firstElementChild)};
  // The lines of a formula that is broken in its sentence. Print is read as one line however often TeX broke it, and so is the page:
  // each piece of the row is moved to where it would stand after the line before.
  const brokenLines = math => {
    const boxes = math.matches('.breaks') && getComputedStyle(math).display === 'inline' ? [...math.getClientRects()] : [];
    let end = boxes[0]?.left;
    return boxes.map(box => { const by = {middle: (box.top + box.bottom) / 2, across: end - box.left, down: boxes[0].top - box.top}; end += box.width; return by; });
  };
  const inOneLine = (found, element, piece) => {
    const box = element.getBoundingClientRect(), off = one => Math.abs(one.middle - (box.top + box.bottom) / 2), next = found.rows[found.row + 1];
    if (next && off(next) < off(found.rows[found.row])) found.row += 1;
    found.right = Math.max(found.right, box.right);
    const {across, down} = found.rows[found.row], from = [found.signs.length, found.lines.length];
    piece();
    const move = one => {
      for (const side of ['left', 'right', 'start', 'end']) if (side in one) one[side] = round(one[side] + across);
      for (const side of ['top', 'bottom', 'line']) if (side in one) one[side] = round(one[side] + down);
      if (one.box) move(one.box);
    };
    found.signs.slice(from[0]).forEach(move);
    found.lines.slice(from[1]).forEach(move);
  };
  const walk = (found, element) => {
    if (/^(annotation|annotation-xml)$/.test(element.localName) || element.getClientRects().length === 0) return;
    if (found.rows.length > 1 && element.parentElement.matches('.breaks') && !element.matches('.breaks')) inOneLine(found, element, () => paint(found, element));
    else paint(found, element);
  };
  const paint = (found, element) => {
    found.lines.push(...styled(element));
    if (/^(mi|mn|mo|mtext|ms)$/.test(element.localName)) {
      if (element.localName === 'mtext' && element.querySelector('math, svg')) parts(found, [...element.children]);
      else found.signs.push(...token(element));
    } else if (HANDLERS[element.localName]) HANDLERS[element.localName](found, element);
    else parts(found, [...element.children]);
  };
  // The number of a display stands beside its formula, in the same block.
  const numbers = (found, math) => {
    if (math.getAttribute('display') !== 'block') return;
    const from = found.signs.length;
    [...math.closest('.display_math')?.querySelectorAll(':scope > [data-kind="text"]') || []].forEach(element => found.signs.push(...token(element)));
    found.signs.slice(from).forEach(one => { one.label = true; });
  };
  // The marks of notes beside a formula: print may have them in it.
  const marks = math => {
    const display = math.closest('.display_math'), own = math.closest('[data-kind="math"]') || math;
    const beside = display ? [...display.querySelectorAll(':scope > [data-kind="note_reference"]')] : [own.nextSibling].filter(one => one?.matches?.('[data-kind="note_reference"]'));
    return beside.map(one => one.textContent.trim());
  };
  const COLUMN = document.querySelector('main')?.getBoundingClientRect();
  // The nearest box around a formula that cuts off what leaves it: the browser paints nothing there. scrolls: it is the box of a display,
  // or one as wide as the column, that the reader can move sideways, with the keyboard too. A small box in a table's cell is none.
  // An element in a line cuts nothing off, whatever its style says (the frame of a margin note).
  const moves = (box, style) => /auto|scroll/.test(style.overflowX) && box.scrollWidth > box.clientWidth && box.tabIndex >= 0;
  const wide = (math, box) => math.getAttribute('display') === 'block' || box.clientWidth > 0.9 * COLUMN.width;
  const shownIn = math => {
    for (let box = math.parentElement; box && box !== document.body; box = box.parentElement) {
      const seen = box.getBoundingClientRect(), style = getComputedStyle(box);
      if (style.overflowY !== 'visible' && style.display !== 'inline' && seen.width > 1 && seen.height > 1) {
        const left = seen.left + box.clientLeft, top = seen.top + box.clientTop;
        return {left: round(left), right: round(left + box.clientWidth), top: round(top), bottom: round(top + box.clientHeight),
          scrolls: moves(box, style) && wide(math, box), small: moves(box, style) && !wide(math, box)};
      }
    }
    return null;
  };
  const shows = (view, one) => !view || Math.min(one.bottom, view.bottom) - Math.max(one.top, view.top) > 0.3 * Math.min(one.bottom - one.top, 4);
  // A formula hidden from screen readers is seen all the same when it is drawn (a table's header, said in words beside it).
  const drawn = math => !math.closest('[aria-hidden="true"]') || math.getClientRects().length > 0;
  return [...document.querySelectorAll('main math[id]')].filter(math => math.id && drawn(math)).map(math => {
    const found = {signs: [], lines: [], rows: brokenLines(math), row: 0, right: 0};
    walk(found, math);
    const view = shownIn(math);
    // The right edge of the column for a formula in one line: as far from its end as the rightmost piece is from the edge. A display may
    // use the margin beside the column, which its own box ends in.
    const {rows, right} = found, own = math.getAttribute('display') === 'block' ? view?.right ?? 0 : 0;
    const column = round(Math.max(COLUMN.right, own) + (rows.length > 1 ? Math.max(...found.signs.map(one => one.right)) - right : 0));
    for (const key of ['rows', 'row', 'right']) delete found[key];
    numbers(found, math);
    found.lines = found.lines.filter(one => shows(view, one));
    found.signs = found.signs.filter(one => shows(view, one.bar ? one.box : one));
    return {id: math.id, display: math.getAttribute('display') === 'block', aligned: !!math.querySelector('mtable.align'), text: [...(math.getAttribute('alttext') || math.textContent)].slice(0, 90).join(''), view, column, marks: marks(math), ...found};
  });
})()
