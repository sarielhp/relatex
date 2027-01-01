(() => {
  // The primes of the page's formulas that stand in a script, one per size and base: the height of the ink of one, and how far
  // its foot stands above the baseline of a base of one letter, both in the size of that base. The ink is that of the font the
  // browser takes for the sign.
  const PRIME = /^[\u2032-\u2037\u2057]+$/u, pen = document.createElement('canvas').getContext('2d'), found = new Map();
  const drawn = element => {
    const style = getComputedStyle(element), size = parseFloat(style.fontSize), range = document.createRange();
    range.selectNodeContents(element);
    const line = range.getBoundingClientRect();
    // Measured large: the browser rounds the ink of a small sign to pixels.
    pen.font = `${style.fontStyle} ${style.fontWeight} 1000px ${style.fontFamily}`;
    const ink = pen.measureText(element.textContent.trim()), scale = size / 1000;
    pen.font = `${style.fontStyle} ${style.fontWeight} ${size}px ${style.fontFamily}`;
    const baseline = line.top + pen.measureText('x').fontBoundingBoxAscent;
    return {size, baseline, top: baseline - ink.actualBoundingBoxAscent * scale, foot: baseline + ink.actualBoundingBoxDescent * scale};
  };
  for (const prime of document.querySelectorAll('main math :is(mo, mi, mn, mtext)')) {
    if (!PRIME.test(prime.textContent.trim()) || prime.children.length > 0 || prime.getClientRects().length === 0) continue;
    const script = prime.closest(':is(msup, msubsup) > :nth-child(n + 2)'), base = script?.parentElement.firstElementChild;
    if (!base) continue;
    const sign = drawn(prime), size = parseFloat(getComputedStyle(base).fontSize);
    const letter = base.children.length === 0 && base.textContent.trim().length > 0 && [...base.textContent.trim()].length === 1;
    const raised = letter ? (drawn(base).baseline - sign.foot) / size : null;
    const row = {sign: prime.textContent.trim(), base: [...base.textContent.trim()].slice(0, 20).join(''), size, height: (sign.foot - sign.top) / size, raised};
    const key = JSON.stringify([row.sign, letter ? row.base : '', size, row.height.toFixed(2), raised?.toFixed(1)]), seen = found.get(key);
    if (seen) seen.count += 1; else found.set(key, {...row, count: 1, id: prime.closest('math').id});
  }
  return [...found.values()];
})()
