// Which of the ids are on the page to be seen: the element of the id draws a text, a picture or a drawing. A
// formula may be there otherwise than as the math that the comparison of formulas reads (a footnote's mark as
// text, a math hidden from a screen reader beside its words).
(ids => ids.filter(id => {
  const element = document.getElementById(id);
  if (!element) return false;
  const inked = box => box.width > 0.5 && box.height > 0.5;
  return [element, ...element.querySelectorAll('*')].some(part => {
    if (getComputedStyle(part).visibility !== 'visible') return false;
    if (/^(img|svg)$/.test(part.localName)) return inked(part.getBoundingClientRect());
    return [...part.childNodes].some(node => {
      if (node.nodeType !== Node.TEXT_NODE || !node.data.trim()) return false;
      const range = document.createRange();
      range.selectNodeContents(node);
      return [...range.getClientRects()].some(inked);
    });
  });
}))
