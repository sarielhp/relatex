(() => {
  // The cells of the arrays in the page's formulas whose content stands off its side: how far the content is from the left and
  // the right end of its cell inside its padding and its lines, in em, beside the alignment the page declares for the cell.
  const found = new Map();
  for (const cell of document.querySelectorAll('main math[id] mtd')) {
    const style = getComputedStyle(cell), align = style.textAlign.replace('-webkit-', ''), size = parseFloat(style.fontSize);
    const boxes = [...cell.children].map(child => child.getBoundingClientRect()).filter(box => box.width > 0);
    if (!boxes.length || !/^(left|center|right)$/.test(align)) continue;
    const box = cell.getBoundingClientRect();
    const left = (Math.min(...boxes.map(part => part.left)) - box.left - parseFloat(style.borderLeftWidth) - parseFloat(style.paddingLeft)) / size;
    const right = (box.right - parseFloat(style.borderRightWidth) - parseFloat(style.paddingRight) - Math.max(...boxes.map(part => part.right))) / size;
    const off = align === 'left' ? left : align === 'right' ? right : (left - right) / 2;
    const id = cell.closest('math').id;
    if (Math.abs(off) > 0.1 && !found.has(id)) found.set(id, {id, align, left: Math.abs(left), right: Math.abs(right), text: [...cell.textContent.trim()].slice(0, 40).join('')});
  }
  return [...found.values()];
})()
