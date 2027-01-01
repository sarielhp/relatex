(index => {
  // The braces over and under parts of the page's formulas, and the lines over and under long ones: their number, or one of them brought into view, with the place of its
  // sign and of the part it belongs to, the base of a mark or the other row of a table of two rows.
  const partOf = sign => {
    for (let element = sign.parentElement; element; element = element.parentElement) {
      if (/^(munder|mover)$/.test(element.localName)) return element.firstElementChild;
      if (element.localName === 'mtr') return element.parentElement.children.length === 2 ? element.nextElementSibling || element.previousElementSibling : null;
      if ([...element.children].filter(child => child.localName !== 'mspace').length !== 1) return null;
    }
    return null;
  };
  // Where the content of an element stands: a cell or a row is as wide as its table.
  const boxes = element => [...element.children].flatMap(child => /^(mtd|mrow|mstyle)$/.test(child.localName) ? boxes(child) :
    child.localName === 'mspace' ? [] : [child.getBoundingClientRect()]).filter(box => box.width > 0);
  // Lines are many: those of parts shorter than LONG, in em, are not looked at.
  const LONG = 4;
  const line = sign => /^[\u203e\u00af_]$/u.test(sign.textContent.trim()) && sign.getAttribute('stretchy') === 'true' &&
    /^(munder|mover)$/.test(sign.parentElement.localName) && sign !== sign.parentElement.firstElementChild &&
    partOf(sign).getBoundingClientRect().width > LONG * parseFloat(getComputedStyle(sign).fontSize);
  const signs = [...document.querySelectorAll('main math mo')].filter(sign =>
    /^[\u23de\u23df]$/u.test(sign.textContent.trim()) ? partOf(sign) : line(sign));
  if (index === null) return signs.length;
  const sign = signs[index], part = partOf(sign), math = sign.closest('math');
  sign.scrollIntoView({block: 'center', inline: 'center'});
  const own = sign.getBoundingClientRect(), found = /^(mtr|mrow|mstyle)$/.test(part.localName) ? boxes(part) : [part.getBoundingClientRect()];
  // A wide display scrolls sideways, and what is out of its box is not painted.
  const view = (sign.closest('.display_math') || document.documentElement).getBoundingClientRect();
  const left = Math.max(view.left, 0, ...(found.length ? [Math.min(...found.map(box => box.left))] : []));
  const right = Math.min(view.right, innerWidth, ...(found.length ? [Math.max(...found.map(box => box.right))] : []));
  return {id: math.id, sign: sign.textContent.trim(), size: parseFloat(getComputedStyle(sign).fontSize),
          x: left + scrollX, y: own.top + scrollY, width: found.length ? right - left : 0, height: own.height};
})
