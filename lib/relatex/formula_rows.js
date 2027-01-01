(() => {
  // The rows of the arrays in the page's formulas where the browser paints them: the line each row stands on, by the letters on
  // it, and how far the boxes in the row reach.
  const pen = document.createElement('canvas').getContext('2d');
  const SCRIPTS = /^(msub|msup|msubsup|munder|mover|munderover|mmultiscripts)$/, ROWS = /^(mtd|mrow|mstyle|mpadded|mphantom|msqrt|menclose)$/;
  // The letters, numbers and small operators on the line of an element: none in a fraction, a script or a table, nor a sign
  // that is centred beside the line.
  const onLine = element => {
    if (element.localName === 'mpadded' && parseFloat(element.getAttribute('voffset')) !== 0 && element.hasAttribute('voffset')) return [];
    if (SCRIPTS.test(element.localName)) return onLine(element.firstElementChild);
    if (ROWS.test(element.localName)) return [...element.children].flatMap(onLine);
    return /^(mi|mn|mtext)$/.test(element.localName) && element.textContent.trim() !== '' ? [element] : [];
  };
  const baseline = element => {
    const style = getComputedStyle(element), range = document.createRange();
    range.selectNodeContents(element);
    pen.font = `${style.fontStyle} ${style.fontWeight} ${style.fontSize} ${style.fontFamily}`;
    pen.fontVariantCaps = style.fontVariantCaps;
    return {y: range.getBoundingClientRect().top + pen.measureText('x').fontBoundingBoxAscent, size: parseFloat(style.fontSize)};
  };
  // What is in a row, without the empty spaces that hold it open.
  const content = element => [...element.children].flatMap(child =>
    /^(mtd|mrow|mstyle)$/.test(child.localName) ? content(child) : child.localName === 'mspace' ? [] : [child.getBoundingClientRect()]);
  const row = element => {
    const letters = [...element.children].filter(cell => cell.getAttribute('intent') !== ':equation-label').flatMap(onLine).map(baseline);
    const boxes = content(element).filter(box => box.height > 0);
    return {line: letters[0]?.y ?? null, size: letters[0]?.size ?? null, top: boxes.length ? Math.min(...boxes.map(box => box.top)) : null,
            bottom: boxes.length ? Math.max(...boxes.map(box => box.bottom)) : null};
  };
  // A brace and its part (math_braces.rb) are no array.
  const braced = table => table.children.length === 2 && (/^\s*\u23df\s*$/u.test(table.children[1].textContent) || /^\s*\u23de\s*$/u.test(table.children[0].textContent));
  return [...document.querySelectorAll('main math[id]')].map(math => {
    const arrays = [...math.querySelectorAll('mtable')].filter(table => table.children.length > 1 && !braced(table));
    return {id: math.id, arrays: arrays.map(table => [...table.children].map(row))};
  }).filter(formula => formula.arrays.length > 0);
})()
