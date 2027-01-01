(() => {
  // The scripts on delimiters of the page's formulas: how far the first sign of each stands from the line of the delimiter, below
  // it positive, in the size of the delimiter.
  const pen = document.createElement('canvas').getContext('2d');
  const DELIMITER = /^[()[\]{}|\u2223\u2225\u2016\u27e8\u27e9\u230a\u230b\u2308\u2309]$/u;
  const text = element => element.textContent.replace(/[\s\u2061-\u2064]/gu, '');
  const token = element => {
    while (/^(mrow|mstyle|mpadded)$/.test(element.localName) && element.firstElementChild) {
      if (parseFloat(element.getAttribute('voffset') || '0') !== 0) return null;
      element = element.firstElementChild;
    }
    return /^(mi|mn|mo|mtext)$/.test(element.localName) && text(element) !== '' ? element : null;
  };
  const baseline = element => {
    const style = getComputedStyle(element), range = document.createRange();
    range.selectNodeContents(element);
    pen.font = `${style.fontStyle} ${style.fontWeight} ${style.fontSize} ${style.fontFamily}`;
    return {y: range.getBoundingClientRect().top + pen.measureText('x').fontBoundingBoxAscent, size: parseFloat(style.fontSize)};
  };
  const PARTS = {msub: ['sub'], msup: ['sup'], msubsup: ['sub', 'sup']};
  const place = (element, index) => {
    const line = baseline(token(element.children[0])), first = token(element.children[index + 1]);
    return first ? (baseline(first).y - line.y) / line.size : null;
  };
  // A delimiter of a size of its own is a box to TeX, whose scripts stand at its ends.
  const carriers = [...document.querySelectorAll('main math[id] :is(msub, msup, msubsup)')].filter(element => {
    const sign = token(element.children[0]);
    return sign && DELIMITER.test(text(element.children[0])) && !sign.hasAttribute('minsize');
  });
  const found = carriers.map(element => ({id: element.closest('math').id, sign: text(element.children[0]),
    ...Object.fromEntries(PARTS[element.localName].map((part, index) =>
      [part, {text: text(element.children[index + 1]), place: place(element, index)}]))}));
  // Where the browser puts the same scripts on the letter x, in the same places of the page.
  const bases = carriers.map(element => element.children[0]);
  carriers.forEach(element => {
    const letter = document.createElementNS('http://www.w3.org/1998/Math/MathML', 'mi');
    letter.textContent = 'x';
    element.replaceChild(letter, element.children[0]);
  });
  carriers.forEach((element, at) => PARTS[element.localName].forEach((part, index) => {
    found[at][part].letter = place(element, index);
  }));
  carriers.forEach((element, at) => element.replaceChild(bases[at], element.children[0]));
  return found;
})()
