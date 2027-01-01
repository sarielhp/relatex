(LINES => {
  // Where the browser paints the accents it stretches. Their boxes say nothing of it: an accent whose box has no width may be painted
  // over its letters, beside them or not at all. So the page is painted with these accents alone, neighbours in different colours, and
  // the ink is read from the picture (painted.go). window.relatexPainted: accent => its ink from the corner of its base, or null.
  // So it is with an arrow that carries a label: it is painted as long as the label, and its box is that of the plain sign.
  // The line of a fraction and that of a root are read in the same way, on a page of their own (LINES) shown larger: neither is halfway between
  // the parts or at the edge of a box.
  const BRACE = /^[\u23b4\u23b5\u23dc-\u23e1]$/u, ARROW = /^[\u2190\u2192\u2194\u21d0\u21d2\u21d4]$/u, reach = LINES ? 2 : 24;
  const COLOURS = [[1, 0, 0], [0, 1, 0], [0, 0, 1], [0, 1, 1], [1, 0, 1], [1, 1, 0]];
  const marks = LINES ? [...document.querySelectorAll('main math[id] :is(mfrac, msqrt, mroot)')] :
    [...document.querySelectorAll('main math[id] :is(mover, munder, munderover) > mo[stretchy="true"]')]
      .filter(mark => mark === mark.parentElement.firstElementChild ? ARROW.test(mark.textContent.trim()) : !BRACE.test(mark.textContent.trim()));
  // The shadow of an accent stays: the browser paints of a stretched sign only what lies within its box and its shadow.
  const own = new CSSStyleSheet();
  own.replaceSync(`*, *::before, *::after { color: transparent !important; background: none !important; border-color: transparent !important;
    text-shadow: none !important; text-decoration-color: transparent !important; overflow: visible !important;
    -webkit-text-fill-color: currentcolor !important; } :not(math, math *) { box-shadow: none !important; } html { background: #fff !important; }
    img, svg, picture, video, canvas, iframe, object, li::marker { visibility: hidden !important; }
    ${COLOURS.map((colour, index) => `math [data-painted="${index}"] { color: rgb(${colour.map(part => part * 255)}) !important; }`).join('\n')}`);
  document.adoptedStyleSheets = [...document.adoptedStyleSheets, own];
  // The page is shown larger while it is painted (painted.go); places are in the pixels of the page as it is read.
  const larger = parseFloat(document.documentElement.style.zoom) || 1;
  const placed = element => { const box = element.getBoundingClientRect(); return {left: (box.left + scrollX) / larger, right: (box.right + scrollX) / larger, top: (box.top + scrollY) / larger, bottom: (box.bottom + scrollY) / larger}; };
  // The baseline of the first letter in a fraction or a root, or the top of its box: from there its line is as far on the page as on the larger
  // one, whose boxes are rounded otherwise.
  const pen = new OffscreenCanvas(1, 1).getContext('2d');
  window.relatexBaseline = element => {
    const times = parseFloat(document.documentElement.style.zoom) || 1, walker = document.createTreeWalker(element, NodeFilter.SHOW_TEXT);
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      const range = document.createRange(), style = getComputedStyle(node.parentElement);
      range.selectNodeContents(node);
      const box = range.getBoundingClientRect();
      if (!/[\p{L}\p{N}\p{S}\p{P}]/u.test(node.data) || box.height === 0) continue;
      pen.font = `${style.fontStyle} ${style.fontWeight} ${parseFloat(style.fontSize) * times}px ${style.fontFamily}`;
      return (box.top + pen.measureText('x').fontBoundingBoxAscent) / times;
    }
    return element.getBoundingClientRect().top / times;
  };
  const boxes = marks.map(mark => {
    const first = LINES ? mark : mark.parentElement.firstElementChild, base = placed(first);
    const box = placed(mark === first && !LINES ? mark.parentElement : mark);
    return {left: Math.min(base.left, box.left) - reach, right: Math.max(base.right, box.right) + reach,
      top: Math.min(base.top, box.top) - reach, bottom: Math.max(base.bottom, box.bottom) + reach,
      corner: [base.left, LINES ? window.relatexBaseline(mark) + scrollY / larger : base.top]};
  });
  // An accent has none of the colours of those that are painted in the part of the page where its own ink is looked for.
  const meet = (one, other) => one.left < other.right - reach && other.left < one.right - reach && one.top < other.bottom - reach && other.top < one.bottom - reach;
  const colours = [];
  boxes.forEach((box, index) => {
    const near = new Set(colours.slice(-60).filter((colour, at) => meet(box, boxes[Math.max(0, index - 60) + at])));
    colours.push([0, 1, 2, 3, 4, 5].map(step => (index + step) % 6).find(colour => !near.has(colour)) ?? index % 6);
  });
  // The colours are rules of a sheet, for an attribute of their own: writing into the style attribute words it anew, and the page has rules for its
  // text ("--after-integral"), so that a formula would move.
  marks.forEach((mark, index) => mark.setAttribute('data-painted', colours[index]));
  window.relatexPainted ||= new Map();
  // The ink of the accents from..to in a picture of the page whose corner is at left, top.
  window.relatexReadInk = async (png, from, to, left, top, scale) => {
    const picture = await createImageBitmap(new Blob([Uint8Array.from(atob(png), letter => letter.charCodeAt(0))]));
    const pen = new OffscreenCanvas(picture.width, picture.height).getContext('2d', {willReadFrequently: true});
    pen.drawImage(picture, 0, 0);
    for (let index = from; index < to; index += 1) window.relatexPainted.set(marks[index], ink(pen, picture, boxes[index], COLOURS[colours[index]], left, top, scale));
    return true;
  };
  const ink = (pen, picture, box, colour, left, top, scale) => {
    const x = Math.max(0, Math.floor((box.left - left) * scale)), y = Math.max(0, Math.floor((box.top - top) * scale));
    const width = Math.min(picture.width, Math.ceil((box.right - left) * scale)) - x, height = Math.min(picture.height, Math.ceil((box.bottom - top) * scale)) - y;
    if (width <= 0 || height <= 0) return null;
    const data = pen.getImageData(x, y, width, height).data, seen = [Infinity, Infinity, -Infinity, -Infinity];
    // A thin line may lie between two rows of pixels and be faint in both: its ends are where it is seen at all, its height is where
    // it is dark, if it is anywhere.
    const faint = [Infinity, -Infinity];
    for (let at = 0; at < data.length; at += 4) {
      if (!colour.every((part, channel) => part ? data[at + channel] > 250 : data[at + channel] < 215)) continue;
      const column = (at / 4) % width, row = Math.floor(at / 4 / width);
      const dark = colour.every((part, channel) => part || data[at + channel] < 140);
      seen[0] = Math.min(seen[0], column); seen[2] = Math.max(seen[2], column + 1);
      faint[0] = Math.min(faint[0], row); faint[1] = Math.max(faint[1], row + 1);
      if (dark) { seen[1] = Math.min(seen[1], row); seen[3] = Math.max(seen[3], row + 1); }
    }
    if (seen[2] < 0) return null;
    const [across, down] = [value => (x + value) / scale + left - box.corner[0], value => (y + value) / scale + top - box.corner[1]];
    const [first, last] = seen[3] < 0 ? faint : [seen[1], seen[3]];
    // The line of a root goes on to its right end: as far down as it is dark there.
    let under = first;
    while (under < last && colour.every((part, channel) => part || data[((under * width) + seen[2] - 2) * 4 + channel] < 140)) under += 1;
    return {left: across(seen[0]), right: across(seen[2]), top: down(first), bottom: down(last), under: down(Math.max(under, first + 1))};
  };
  window.relatexPaintedDone = () => {
    document.adoptedStyleSheets = document.adoptedStyleSheets.filter(one => one !== own);
    marks.forEach(mark => mark.removeAttribute('data-painted'));
    scrollTo({left: 0, top: 0, behavior: 'instant'});
    return true;
  };
  return boxes.map(({left, right, top, bottom}) => [left, right, top, bottom]);
})
