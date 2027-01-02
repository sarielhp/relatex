// The lines of formulas (relatex --open-formulas): a button shows a long formula of the text on lines of its own, and a display that
// does not fit the window shows its lines by itself. Without this script the page is as it was.
(() => {
  'use strict';
  const mathml = 'http://www.w3.org/1998/Math/MathML';
  const formulaOf = lines => {
    const before = lines.previousElementSibling;
    return before.matches('button') ? before.previousElementSibling : before;
  };
  document.documentElement.setAttribute('data-lines-ready', '');

  // The period or comma behind the formula goes with it, and the space after it goes; both come back.
  const punctuation = lines => {
    const walker = document.createTreeWalker(lines.closest('p, li, dd, td, div') || document.body, NodeFilter.SHOW_TEXT);
    walker.currentNode = lines;
    let node = walker.nextNode();
    while (node && (lines.contains(node) || node.data === '')) node = walker.nextNode();
    const found = node && !node.parentElement.closest('math, button, [hidden]') && /^\s*([.,;:]*)\s*/.exec(node.data);
    if (!found) return null;
    const sign = document.createElementNS(mathml, 'mtext');
    const text = node.data;
    sign.textContent = found[1];
    if (found[1]) Array.from(lines.querySelectorAll('mtd')).at(-1).append(sign);
    node.data = text.slice(found[0].length);
    return () => { node.data = text; sign.remove(); };
  };

  for (const button of document.querySelectorAll('button[data-lines-button]')) {
    const lines = button.nextElementSibling;
    const formula = formulaOf(lines);
    let giveBack = null;
    formula.setAttribute('data-lines-of', 'text');
    const toggle = () => {
      const open = lines.hidden;
      button.setAttribute('aria-expanded', String(open));
      lines.hidden = !open;
      formula.toggleAttribute('hidden', open);
      if (giveBack) giveBack();
      giveBack = open ? punctuation(lines) : null;
    };
    button.addEventListener('click', toggle);
    for (const form of [formula, lines]) {
      form.addEventListener('click', () => {
        if (getSelection().isCollapsed) toggle();
      });
    }
  }

  const displays = Array.from(document.querySelectorAll('[data-lines="display"]'), lines => {
    const formula = formulaOf(lines);
    formula.setAttribute('data-lines-of', 'display');
    return { lines, formula, box: lines.closest('.display_math') };
  });
  const overflows = ({ formula, box }) => {
    for (let element = formula.parentElement; element && box.contains(element); element = element.parentElement) {
      if (element.clientWidth && element.scrollWidth > element.clientWidth + 1) return true;
    }
    return formula.getBoundingClientRect().width > box.clientWidth + 1;
  };
  const show = (display, asLines) => {
    display.lines.hidden = !asLines;
    display.formula.toggleAttribute('hidden', asLines);
  };
  // All are measured first and changed after: one layout for the page, not one for each formula. What the reader looks at stays in
  // its place: the page grows and shrinks above it meanwhile.
  const fit = (some = displays) => {
    if (!some.length) return;
    const root = document.documentElement;
    const seen = document.elementFromPoint(innerWidth / 2, innerHeight / 3);
    const anchor = seen && (seen.closest('.display_math, p, li, h1, h2, h3, h4, table, figure') || seen);
    const top = anchor && anchor.getBoundingClientRect().top;
    root.style.overflowAnchor = 'none';
    for (const display of some) show(display, false);
    const wide = some.map(overflows);
    some.forEach((display, i) => { if (wide[i]) show(display, true); });
    if (anchor && scrollY > 0) scrollBy({ top: anchor.getBoundingClientRect().top - top, behavior: 'instant' });
    requestAnimationFrame(() => root.style.removeProperty('overflow-anchor'));
  };
  let timer;
  let width = innerWidth;
  addEventListener('resize', () => {
    if (innerWidth === width) return; // a phone's address bar
    width = innerWidth;
    clearTimeout(timer);
    timer = setTimeout(() => fit(), 150);
  });
  // A folded derivation opens: what is in it has its size only now.
  document.addEventListener('toggle', event => fit(displays.filter(display => event.target.contains(display.box))), true);
  if (document.fonts) document.fonts.ready.then(() => fit());
  addEventListener('load', () => fit());
})();
