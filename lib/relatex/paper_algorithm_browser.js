(() => {
  // The lines of every paragraph outside tables and notes, as the browser sets them: the lines a <br> ends, each
  // with the left edges of its first characters and formulas, and the upright rules drawn among its words. A paragraph
  // that holds a table or a listing has no lines of its own here.
  const SHOWN = 12;
  const box = rect => ({left: rect.left + scrollX, right: rect.right + scrollX, top: rect.top + scrollY, bottom: rect.bottom + scrollY});
  const seen = element => getComputedStyle(element).visibility === 'visible' && getComputedStyle(element).display !== 'none';
  // The level a listener hears before a line: clipped text of its own, which takes no room (go/internal/html/programlevels.go).
  const clipped = element => {
    const style = getComputedStyle(element);
    return style.position === 'absolute' && style.overflow === 'hidden' && style.clipPath === 'inset(50%)' &&
      element.offsetWidth <= 1 && element.offsetHeight <= 1;
  };
  const level = element => element.matches('.program [data-program-level]') && !element.children.length && clipped(element);
  // The words, formulas, pictures, upright rules and line ends of an element, in reading order.
  const pieces = function* (element) {
    for (const child of element.childNodes) {
      if (child.nodeType === Node.TEXT_NODE) {
        if (child.textContent.trim() && seen(element)) yield {text: child};
      } else if (child.nodeType === Node.ELEMENT_NODE) {
        if (child.localName === 'br') yield {end: true};
        else if (child.hasAttribute('data-citation-backlinks')) continue;
        else if (level(child)) yield {level: child.textContent};
        else if (child.dataset?.kind === 'rule') yield {rule: child};
        else if (!child.childNodes.length && parseFloat(getComputedStyle(child).borderLeftWidth) > 0) yield {bar: child};
        else if (['math', 'img', 'svg'].includes(child.localName)) yield {solid: child};
        else yield* pieces(child);
      }
    }
  };
  const range = document.createRange();
  const characters = node => {
    const found = [];
    let at = 0;
    for (const sign of node.data) { // whole letters: 𝑅 has two code units
      const start = at;
      at += sign.length;
      if (found.length >= SHOWN) break;
      if (!sign.trim()) continue;
      range.setStart(node, start);
      range.setEnd(node, at);
      const rect = range.getClientRects()[0];
      if (rect) found.push({sign, ...box(rect)});
    }
    return found;
  };
  const rects = node => { range.selectNodeContents(node); return [...range.getClientRects()].filter(r => r.width > 0).map(box); };
  const upright = rule => { const r = rule.getBoundingClientRect(); return r.height > 6 && r.height > 3 * r.width && seen(rule) ? box(r) : null; };
  const round = value => Math.round(value * 10) / 10;
  const line = parts => {
    const starts = [], all = [], rules = [], bars = [];
    let heard;
    for (const part of parts) {
      if (part.level) { heard = (heard ?? '') + (starts.length ? 'behind words: ' : '') + part.level; continue; }
      if (part.rule) { const drawn = upright(part.rule); if (drawn) rules.push(drawn); continue; }
      if (part.bar) { if (seen(part.bar)) bars.push(box(part.bar.getBoundingClientRect())); continue; }
      const own = part.text ? rects(part.text) : [box(part.solid.getBoundingClientRect())];
      all.push(...own);
      if (starts.length < SHOWN) starts.push(...(part.text ? characters(part.text) : [{sign: '', ...own[0]}]));
    }
    // A bar beside the words is where it belongs; one that goes through them is a rule among them.
    const through = (bar, r) => r.left < bar.left - 1 && bar.left + 1 < r.right && Math.min(r.bottom, bar.bottom) - Math.max(r.top, bar.top) > 3;
    rules.push(...bars.filter(bar => all.some(r => through(bar, r))));
    if (!starts.length) return rules.length ? {starts: [], rules: rules.length} : null;
    // The rows below the first are those of a line too long for the page.
    const under = all.filter(r => r.top >= starts[0].bottom - 1).map(r => r.left);
    return {level: heard, starts: starts.slice(0, SHOWN).map(s => [s.sign, round(s.left)]), under: under.length ? round(Math.min(...under)) : null,
      rules: rules.length};
  };
  const lines = paragraph => {
    const found = [[]];
    for (const piece of pieces(paragraph)) piece.end ? found.push([]) : found.at(-1).push(piece);
    return found.map(line).filter(Boolean);
  };
  // Formulas that begin with the (hanging) indent of their line: in a narrow window, where each is a box that scrolls, it
  // cuts off their first letters.
  const cut = p => [...p.querySelectorAll('[data-kind="math"]')].filter(f => parseFloat(getComputedStyle(f).textIndent) < 0).length;
  const outside = 'table, pre, aside, [data-note], [data-cell-content]';
  return [...document.querySelectorAll('main p[data-block="paragraph"]')].filter(p => !p.closest(outside)).map(p => {
    const place = box(p.getBoundingClientRect());
    return {id: p.id, top: round(place.top), bottom: round(place.bottom), size: parseFloat(getComputedStyle(p).fontSize), cut: cut(p),
      lines: lines(p)};
  });
})()
