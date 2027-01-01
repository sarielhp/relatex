(() => {
  // The texts that are all of a script, where the page shows them in another size than TeX printed them: the width of TeX's box,
  // which the page keeps, in parts of the width of the letters in the text's size (12 pt to an em of the page). TeX shrinks
  // \text{F} of a script to seven tenths, and \mbox{F} not at all, which a mark on the text says, as that of \mbox{\tiny F}: half.
  const found = new Map();
  for (const text of document.querySelectorAll('main math[id] mpadded[width] mtext')) {
    const marked = text.closest('mstyle.printed-size'), box = (marked ?? text).parentElement;
    const script = box.closest('msub, msup, msubsup, munder, mover, munderover');
    if (box.localName !== 'mpadded' || !script || !text.textContent.trim()) continue;
    const part = [...script.children].slice(1).find(child => child.contains(text));
    if (!part || (!marked && (part.querySelectorAll('mi, mn, mo, mtext').length > 1 || text.className))) continue;
    const range = document.createRange();
    range.selectNodeContents(text);
    const letters = range.getBoundingClientRect().width / parseFloat(getComputedStyle(text).fontSize);
    const level = marked?.getAttribute('scriptlevel') ?? null, fits = {0: [0.8, 1.3], 2: [0.4, 0.75]}[level];
    const math = text.closest('math'), id = math.id; // a space at the end of the text is in the box: \text{ def }
    const space = parseFloat(getComputedStyle(text).paddingInlineEnd) / parseFloat(getComputedStyle(math).fontSize);
    const share = (parseFloat(box.getAttribute('width')) / 12 - space) / letters;
    const plain = /^[\x20-\x7e]+$/.test(text.textContent);
    if (letters > 0 && plain && (marked ? !fits || share < fits[0] || share > fits[1] : share > 0.95 && share < 1.1) && !found.has(id))
      found.set(id, {id, share, marked: level, text: [...text.textContent.trim()].slice(0, 40).join('')});
  }
  return [...found.values()];
})()
