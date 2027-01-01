(() => {
  // The page's accents over letters: one per distinct formula markup and sign, painted red on demand.
  const SIGNS = /^[¯^ˆ˜~‾→˙¨ˇ˘´`˚⃗̂̃̄̇̈̌̆]$/u, found = new Map(), elements = [];
  for (const over of document.querySelectorAll('main math mover')) {
    const [base, sign] = over.children;
    if (!sign || sign.localName !== 'mo' || !SIGNS.test(sign.textContent.trim())) continue;
    const key = over.outerHTML, seen = found.get(key);
    if (seen) { seen.count += 1; continue; }
    const size = parseFloat(getComputedStyle(sign).fontSize);
    if (over.getBoundingClientRect().width === 0 || getComputedStyle(over).visibility !== 'visible') continue;
    found.set(key, {index: elements.length, sign: sign.textContent.trim(), base: base.textContent.trim(), count: 1, size});
    elements.push(over);
  }
  // Only the measured accent is painted while it is measured: its letter black, the accent red, all else not at all.
  const alone = new CSSStyleSheet();
  alone.replaceSync(`body *:not([data-accent-probe], [data-accent-probe] *) { color: transparent !important;
    background: none !important; border-color: transparent !important; text-decoration-color: transparent !important; }
    [data-accent-probe], [data-accent-probe] * { color: rgb(0, 0, 0) !important; background: transparent !important; }
    [data-accent-probe] > mo:nth-child(2) { color: rgb(255, 0, 0) !important; }`);
  // Chrome photographs nothing of these colours outside its window: the accent is brought into it, and its place told.
  window.relatexAccentPaint = index => {
    const over = elements[index], size = parseFloat(getComputedStyle(over.children[1]).fontSize);
    over.toggleAttribute('data-accent-probe', true);
    document.adoptedStyleSheets = [alone];
    over.scrollIntoView({block: 'center', inline: 'center', behavior: 'instant'});
    // An accent under a superscript stands over its box, and the upper one of two higher still (MathAccentHeight).
    const box = over.getBoundingClientRect(), top = Math.max(0, box.y + scrollY - size);
    return {x: Math.max(0, box.x + scrollX - size / 2), y: top, width: box.width + size, height: box.bottom + scrollY + 1 - top};
  };
  window.relatexAccentRestore = index => {
    elements[index].toggleAttribute('data-accent-probe', false);
    document.adoptedStyleSheets = [];
    for (let e = elements[index].parentElement; e; e = e.parentElement) e.scrollLeft = e.scrollTop = 0;
  };
  return [...found.values()];
})()
