(() => {
  const attributes = e => [...e.attributes].map(a => a.name).sort();
  const visible = e => {
    const style = getComputedStyle(e), box = e.getBoundingClientRect();
    if (style.visibility !== 'visible' || style.display === 'none' || box.width <= 0 || box.height <= 0) return false;
    for (let node = e; node; node = node.parentElement) if (getComputedStyle(node).opacity !== '1') return false;
    return true;
  };
  // What assistive technology is given of an element: its text in order, U+FFFC for an exposed formula, a label
  // in place of what it labels, nothing for what is hidden. Images are checked with their descriptions.
  const heard = e => {
    if (e.nodeType === Node.TEXT_NODE) return e.data;
    if (e.nodeType !== Node.ELEMENT_NODE || e.getAttribute('aria-hidden') === 'true' || e.inert || e.localName === 'svg' || e.localName === 'img') return '';
    const style = getComputedStyle(e);
    if (style.display === 'none' || style.visibility !== 'visible') return '';
    for (const label of ['aria-label', 'aria-labelledby', 'aria-description', 'aria-describedby', 'title'])
      if (e.localName !== 'a' && e.hasAttribute(label)) return `[${label} ${e.getAttribute(label)}]`;
    const role = e.getAttribute('role');
    if (role && e.localName !== 'a' && !['none', 'presentation', 'group', 'list', 'listitem'].includes(role)) return `[role ${role}]`;
    return e.localName === 'math' ? '\uFFFC' : [...e.childNodes].map(heard).join('');
  };
  // What the element shows as text, in the same terms: only decoration, a formula with words beside it and the content
  // a header's one name stands for are left out.
  const shown = e => {
    if (e.nodeType === Node.TEXT_NODE) return e.data;
    if (e.nodeType !== Node.ELEMENT_NODE || e.matches('[data-rich-rule], [data-rule], dt.description-term, svg, img')) return '';
    const named = [...e.parentElement.children].some(sibling => sibling !== e && sibling.hasAttribute('data-header-name'));
    if (named && (e.dataset.cellContent !== undefined || e.matches('[data-kind="math"] > span[aria-hidden="true"]:has(> math:only-child)'))) return '';
    return e.localName === 'math' ? '\uFFFC' : [...e.childNodes].map(shown).join('');
  };
  // A name as the page writes it: clipped text that says nothing of itself but its language.
  const nameMark = e => {
    const style = getComputedStyle(e);
    return {language: e.getAttribute('lang'), attributes: attributes(e).filter(name => name !== 'lang' && name !== 'xml:lang'), children: e.children.length,
      clipped: style.position === 'absolute' && style.overflow === 'hidden' && style.clipPath === 'inset(50%)' &&
        parseFloat(style.width) <= 1 && parseFloat(style.height) <= 1};
  };
  // The clipped names of a rich cell's formulas (decision 095): one for the whole cell, or one in each formula.
  const formulaNames = cell => {
    const owner = e => e.closest('[data-rich-cell]'), own = e => owner(e) === cell;
    let header = null;
    for (let e = cell; e; e = e.parentElement?.closest('th[data-rich-cell]')) if (e.tagName === 'TH') header = e;
    const linked = e => [...e.querySelectorAll('[data-kind="math"]')].some(m => m.closest('a') || m.querySelector('a'));
    const table = header?.closest('table');
    const names = [...cell.querySelectorAll('[data-header-name]')].filter(own);
    return {header: header && [table.dataset.repeatOf ?? table.id, header.dataset.richCell], header_linked: header !== null && linked(header),
      linked: linked(cell), heard: header ? heard(cell) : '', shown: header ? shown(cell) : '',
      marks: names.map(nameMark), buried: header !== null && (header.closest('[aria-hidden="true"], [inert]') !== null || getComputedStyle(header).visibility !== 'visible'),
      hidden: cell.querySelector(':scope > [data-cell-content]')?.getAttribute('aria-hidden') === 'true',
      whole: names.filter(e => !e.closest('[data-kind="math"]')).map(e => e.textContent),
      formulas: [...cell.querySelectorAll('[data-kind="math"]')].filter(own).map(e => {
        const math = e.querySelector('math');
        return {node: math.id || e.dataset.repeatOf, linked: !!(e.closest('a') || e.querySelector('a')), 
          hidden: math.parentElement !== e && math.parentElement.getAttribute('aria-hidden') === 'true',
          heard: header ? heard(e) : '', names: [...e.querySelectorAll('[data-header-name]')].map(n => n.textContent)};
      })};
  };
  // The width a cell's content needs, its widest entry that does not break with the space beside it. All are read in one
  // layout before anything else is measured, and the page is left as it was. A text that stands out of its cell needs nothing
  // of it, nor of a cell with its table inside.
  const contents = [...document.querySelectorAll('main [data-rich-cell] > [data-cell-content]')].filter(e => e.style.width !== '0px'), styles = contents.map(e => e.getAttribute('style'));
  for (const e of contents) { e.style.minWidth = '0'; e.style.width = 'min-content'; }
  const needs = new Map(contents.map(e => { const own = getComputedStyle(e);
    return [e, ['width', 'marginLeft', 'marginRight'].reduce((sum, name) => sum + parseFloat(own[name]), 0)]; }));
  contents.forEach((e, index) => e.setAttribute('style', styles[index]));
  // How far the first line of a cell is lowered: the height of the box before its first letter, 0 without one.
  const lead = inner => {
    const line = inner?.dataset.lead === 'paragraph' ? inner.querySelector(':scope > p') : inner;
    return line && getComputedStyle(line, '::before').content !== 'none' ? parseFloat(getComputedStyle(line, '::before').height) : 0;
  };
  // Whether the box of a table without a grid stands on one line with the box of another one: the authors of a title.
  const besideBox = table => {
    const box = table.closest(".table-scroll"), next = (e, step) => { let one = e?.[step]; while (one?.hasAttribute("data-line-break")) one = one[step]; return one; };
    return !!box && table.getAttribute("role") === "presentation" && getComputedStyle(box).display === "inline-block" &&
      ["previousElementSibling", "nextElementSibling"].some(step => next(box, step)?.classList.contains("table-scroll"));
  };
  const size = e => ({width: e.getBoundingClientRect().width, height: e.getBoundingClientRect().height});
  const baseline = (text, cell) => {
    const marker = document.createElement('span');
    marker.style.cssText = 'display:inline-block;width:0;height:0;font-size:0;line-height:0;margin:0;padding:0;border:0;vertical-align:baseline';
    text.append(marker);
    const result = marker.getBoundingClientRect().top - cell.getBoundingClientRect().top;
    marker.remove();
    return result;
  };
  // Each table is measured with its top scrolled to the viewport's: client rects are single floats,
  // so far down a long page (a book, 2^18 px and more) a box rounds to 1/32 px or coarser.
  const [scrollX, scrollY] = [window.scrollX, window.scrollY];
  const rem = parseFloat(getComputedStyle(document.documentElement).fontSize);
  const tables = [...document.querySelectorAll('main table')].map(table => (window.scrollBy(0, table.getBoundingClientRect().top), {
    id: table.id, ...(table.dataset.repeatOf === undefined ? {} : {repeat_of: table.dataset.repeatOf,
      repeat_row: Number(table.parentElement.closest('tr[data-occurrence]:not([data-occurrence="0"])')?.dataset.occurrence ?? 0)}), kind: table.dataset.kind, text: table.textContent, beside_box: besideBox(table), parent_text: table.parentElement.textContent, attributes: attributes(table), name: table.getAttribute('aria-labelledby'), ...size(table), rem, visible: visible(table),
    shape: [...table.children].map(e => ({tag: e.tagName, attributes: attributes(e)})),
    ...(table.dataset.schema === 'table-2' ? {schema: 'table-2',
      columns: [...table.querySelectorAll(':scope > colgroup > col')].map(col => ({width_sp: Number(col.dataset.widthSp), ...size(col)}))} : {}),
    rows: [...table.rows].map((row, rowIndex) => ({
      attributes: attributes(row), shape: [...row.children].map(e => e.tagName),
      ...(row.dataset.row !== undefined ? {rich_row: {row:Number(row.dataset.row),page:Number(row.dataset.page),
        occurrence:Number(row.dataset.occurrence),role:row.dataset.role}} : {}),
      cells: [...row.cells].map((cell, column) => {
        const text = cell.querySelector(':scope > [data-cell-text]'), style = text && getComputedStyle(text);
        const cellBox = cell.getBoundingClientRect();
        return {tag: cell.tagName, ...(cell.id ? {id:cell.id} : {}), ...(cell.hasAttribute('scope') ? {scope: cell.getAttribute('scope')} : {}),
          ...(cell.hasAttribute('tabindex') ? {tabindex: cell.getAttribute('tabindex')} : {}),
          ...(cell.hasAttribute('headers') ? {headers: cell.getAttribute('headers')} : {}),
          text_content: cell.textContent, attributes: attributes(cell), ...size(cell), visible: visible(cell), left: cellBox.left - table.getBoundingClientRect().left,
          top: cellBox.top - table.getBoundingClientRect().top,
          ...(cell.dataset.richCell ? {formula_names: formulaNames(cell), rich: {
            metadata: JSON.parse(cell.dataset.cellMeta), rowspan: cell.rowSpan, colspan: cell.colSpan,
            alignment: getComputedStyle(cell).textAlign, vertical_align: getComputedStyle(cell).verticalAlign,
            wrapping: getComputedStyle(cell).whiteSpace, background: getComputedStyle(cell).backgroundColor,
            // A cell's inner offset: its padding plus its content's margin.
            ...(() => { const inner = cell.querySelector(':scope > [data-cell-content]'), own = getComputedStyle(cell), content = inner ? getComputedStyle(inner) : null;
              return {needs: needs.get(inner) ?? 0, lead: lead(inner), padding_left: parseFloat(own.paddingLeft) + (content ? parseFloat(content.marginLeft) : 0),
                padding_right: parseFloat(own.paddingRight) + (content ? parseFloat(content.marginRight) : 0)}; })(),
            rules: [...cell.querySelectorAll(':scope > [data-rich-rule]')].map(rule => {
              const box = rule.getBoundingClientRect(), style = getComputedStyle(rule);
              return {metadata: JSON.parse(rule.dataset.richRule), hidden: rule.getAttribute('aria-hidden'),
                visible: visible(rule), position: style.position, background: style.backgroundColor, image: style.backgroundImage, color: style.color,
                text: rule.textContent, children: rule.children.length,
                left: box.left - cellBox.left, top: box.top - cellBox.top, width: box.width, height: box.height};
            })}} : {}),
          shape: [...cell.children].map(e => e.hasAttribute('data-cell-text') ? 'text' : e.dataset.rule),
          text: text && {attributes: attributes(text), children: text.children.length, visible: visible(text),
            ...size(text), lead: lead(text), font_size: parseFloat(style.fontSize), line_height: parseFloat(style.lineHeight), baseline: baseline(text, cell), alignment: style.textAlign, color: style.color,
            run_colors: [...text.children].map(run => getComputedStyle(run).color)},
          rules: [...cell.querySelectorAll(':scope > [data-rule]')].map(rule => {
            const box = rule.getBoundingClientRect(), style = getComputedStyle(rule);
            return {kind: rule.dataset.rule, row: rowIndex, column, attributes: attributes(rule),
              children: rule.children.length, text: rule.textContent, hidden: rule.getAttribute('aria-hidden'),
              visible: visible(rule), left: box.left - cellBox.left, top: box.top - cellBox.top,
              ...size(rule), background: style.backgroundColor, color: style.color, position: style.position};
          })};
      })
    }))
  }));
  window.scrollTo(scrollX, scrollY);
  return tables;
})()
