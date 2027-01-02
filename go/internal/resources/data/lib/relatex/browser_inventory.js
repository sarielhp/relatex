(() => {
  // The HTML writer adds ids and link-target row tabindex to the math tree; it compares content.
  // The fragment a link names: a link the writer points at the display holding a row of a formula
  // names the row (data-row-target). The whole inventory pairs each such href with the display of
  // its row (rowLinks, rowDisplays: Go verifyRowLinks, Ruby RowLinks), which a split book may hold
  // on another page.
  // A piece of a reference link's run reads the run's target.
  const linkTarget = piece => (a => a.dataset.rowTarget ?? a.getAttribute('href').slice(1))(piece.closest('a[data-reference-run]') || piece);
  // A part of a formula in the author's colour reads as the colour the browser computes for it, apart from its style.
  const ink = element => element.namespaceURI.endsWith('MathML') && element.style.color ?
    {color: '#' + getComputedStyle(element).color.match(/^rgb\((\d+), (\d+), (\d+)\)$/).slice(1).map(v => Number(v).toString(16).padStart(2, '0')).join('')} : {};
  const plainStyle = value => value.split(';').filter(rule => !rule.startsWith('color:')).join(';');
  const tree = element => ({
    tag: element.localName, ...ink(element),
    attributes: Object.fromEntries([...element.attributes]
      .filter(a => a.name !== 'id' && !(a.name === 'tabindex' && element.localName === 'mtr'))
      .map(a => [a.name, a.name === 'style' ? plainStyle(a.value) : a.value]).filter(([name, value]) => name !== 'style' || value).sort()),
    children: [...element.childNodes].flatMap(child => {
      if (child.nodeType === Node.ELEMENT_NODE) return [tree(child)];
      if (child.nodeType === Node.TEXT_NODE && child.textContent.trim()) return [child.textContent];
      return [];
    })
  });
  const visible = element => {
    const box = element.getBoundingClientRect();
    return box.width > 0 && box.height > 0 && getComputedStyle(element).visibility === 'visible';
  };
  // Reconstruct the one source cell only for another print in the same
  // table. The image inventory also checks each printed ID, SVG and size.
  const sourceImageID = element => {
    const copy = /^(.*)-print-([1-9]\d*)$/.exec(element.id);
    if (!copy || copy[2] === '1') return element.id;
    const row = element.closest('tr[data-occurrence]:not([data-occurrence="0"])');
    const original = document.getElementById(copy[1]);
    if (!row || !/^[1-9]\d*$/.test(row.dataset.occurrence) ||
        !original?.matches('[data-kind="image"]') || !original.closest('tr[data-occurrence="0"]') ||
        !row.closest('table[data-schema="table-2"]')?.contains(original)) return element.id;
    for (const attr of ['aria-details', 'aria-describedby', 'alt', 'aria-label', 'data-undescribed', 'role']) {
      if (element.getAttribute(attr) !== original.getAttribute(attr)) return element.id;
    }
    return original.id;
  };
  // A table in a later print of a rich row holds no id: it names the table it copies, which must
  // be printed with its id in the first print of a row.
  const tableID = element => {
    const original = !element.id && element.dataset.repeatOf && document.getElementById(element.dataset.repeatOf);
    return original && element.closest('tr[data-occurrence]:not([data-occurrence="0"])') &&
      original.matches('table[data-kind="table_grid"]') && original.closest('tr[data-occurrence="0"]') ? original.id : element.id;
  };
  const bareSpan = element => {
    const type = element.dataset.kind;
if (type === 'table_grid') {
    // A later print of a row may leave a nested table out (the export declares it): the mark
    // stands for the table printed in a first print, and only in a later print.
    if (element.dataset.omittedTable !== undefined) {
      const original = document.getElementById(element.dataset.omittedTable);
      if (!element.hidden || !element.closest('tr[data-occurrence]:not([data-occurrence="0"])') || !original ||
          !original.matches('table[data-kind="table_grid"]') || !original.closest('tr[data-occurrence="0"]'))
        throw new Error('Invalid omitted table mark');
      return bareSpan(original);
    }
  if (element.dataset.schema === 'table-2') {
    const copies = [...element.rows].map(row => [...row.cells]).flat().map(cell => ({
      ...JSON.parse(cell.dataset.cellMeta),
      content: spanList((g => g(g, cell.querySelector(':scope > [data-cell-content]')))((g, el) => [...el.children].flatMap(c => c.hasAttribute('data-cell-block') ? g(g, c) : [c]))),
      rules: [...cell.querySelectorAll(':scope > [data-rich-rule]')].map(rule => JSON.parse(rule.dataset.richRule))
    }));
    const unique = new Map();
    for (const cell of copies) {
      if (unique.has(cell.id) && JSON.stringify(unique.get(cell.id)) !== JSON.stringify(cell)) throw new Error('Repeated rich cell changed content or geometry');
      unique.set(cell.id, cell);
    }
    const cells = [...unique.values()].sort((a,b) => a.row - b.row || a.column - b.column);
    return {type, id: tableID(element), grid: {...JSON.parse(element.dataset.gridMeta), cells}};
  }
  const rule = e => Object.fromEntries((e.dataset.rule === 'vertical' ? ['width','height','depth','x'] : ['width','height','depth','after_row'])
    .map(key => [key, Number(e.getAttribute('data-' + key.replaceAll('_','-')))]));
  const rows = [...element.rows].map(row => [...row.cells].map(cell => ({
    text: cell.querySelector(':scope > [data-cell-text]').textContent,
    width_sp: Number(cell.dataset.widthSp), height_sp: Number(cell.dataset.heightSp), depth_sp: Number(cell.dataset.depthSp),
    font_size_sp: Number(cell.dataset.fontSizeSp),
    borders: [...cell.querySelectorAll(':scope > [data-rule="vertical"]')].map(rule),
    ...(() => {
      const runs = [...cell.querySelector(':scope > [data-cell-text]').children].map(e => ({
        text: e.textContent, ...(e.dataset.textStyle ? {style: JSON.parse(e.dataset.textStyle)} : {}),
        ...(e.hasAttribute('lang') ? {lang: e.getAttribute('lang')} : {})
      }));
      return runs.length ? {runs} : {};
    })()
  })));
  return {type, id: tableID(element), grid: {preamble: element.dataset.preamble, width_sp: Number(element.dataset.widthSp), rows,
    horizontal_borders: [...element.querySelectorAll('[data-rule="horizontal"]')].map(rule)}};
}
if (type === 'image') return {type, id: sourceImageID(element), asset: element.dataset.asset, width_sp: Number(element.dataset.widthSp), height_sp: Number(element.dataset.heightSp),
  ...(element.dataset.placement ? {placement: JSON.parse(element.dataset.placement), depth_sp: Number(element.dataset.depthSp)} : {}),
  // A figure description (relatex/alt.toml); data-undescribed marks a placeholder, never an alt. A
  // linked figure must expose its interior anchors to assistive technology.
  ...(element.localName === 'svg' ? (element.getAttribute('role') === (element.querySelector('a') ? 'graphics-document' : 'img') &&
    element.getAttribute('aria-label') && !element.hasAttribute('data-undescribed') ?
    {alt: element.getAttribute('aria-label')} : {}) :
    element.getAttribute('alt') && !element.hasAttribute('data-undescribed') ? {alt: element.getAttribute('alt')} : {}),
  // A decorative image (decision 096): an empty alternative screen readers skip.
  ...(element.getAttribute('alt') === '' && element.getAttribute('role') === 'presentation' ? {decorative: true} : {}),
  // A long description (decision 110): the text the image names with aria-describedby, inside the
  // disclosure it names with aria-details; a caption's aria-describedby is no long description.
  ...(element.hasAttribute('aria-details') ? {long_description: (() => {
    const text = document.getElementById(element.getAttribute('aria-describedby'));
    const disclosure = document.getElementById(element.getAttribute('aria-details') ?? '');
    return disclosure?.matches('details[data-kind="long-description"]') && disclosure.contains(text) ? text.textContent : '';
  })()} : {}),
  // A figure's details (decision 125): the text of the disclosure nested in the long description's,
  // read only there; the document's description_details must equal it, present iff the page shows one.
  ...(() => {
    const disclosure = document.getElementById(element.getAttribute('aria-details') ?? '');
    if (!disclosure?.matches('details[data-kind="long-description"]')) return {};
    const nested = disclosure.querySelectorAll(':scope > details.figure-details');
    return nested.length ? {description_details: [...nested].map(d => d.querySelector(':scope > p')?.textContent ?? '').join('\n')} : {};
  })()};
    // A formula inside a \hyperref text is the link itself: its label and the target it opens.
    if (type === 'math') return {type, node: element.querySelector('math').id || element.dataset.repeatOf,
      ...(element.dataset.referenceLabel ? {link_label: element.dataset.referenceLabel, link_target: linkTarget(element)} : {})};
    if (type === 'note_reference') {
      let callsite = element.id;
      // Only a later print of a rich table row may refer to the original
      // marker. The full cell comparison below still checks its text and target.
      if (!element.hasAttribute('id') && element.dataset.repeatOf) {
        const row = element.closest('tr[data-occurrence]:not([data-occurrence="0"])');
        const original = document.getElementById(element.dataset.repeatOf);
        if (row && /^[1-9]\d*$/.test(row.dataset.occurrence) && original?.matches('a[data-kind="note_reference"]') &&
            original.closest('tr[data-occurrence="0"]') && row.closest('table[data-schema="table-2"]')?.contains(original)) {
          callsite = original.id;
        }
      }
      return {type, text: element.textContent, target: element.getAttribute('href').slice(1), callsite};
    }
    // An author's QED mark (decision 176) shows its glyphs or its image; a drawn one shows the open square.
    if (type === 'symbol') return {type, name: element.dataset.name,
      ...(element.dataset.mark === 'text' ? {text: element.textContent} : {}),
      ...(element.dataset.mark === 'image' ? {image: bareSpan(element.querySelector(':scope > [data-kind="image"]'))} : {})};
    if (type === 'rule') {
      // The painted box must show at its TeX size; a different size reports what showed. The ground of words in a line has that of the text
      // around it, as the page sets it.
      const inPrint = sp => sp * 96 / (65536 * 72.27), box = element.getBoundingClientRect();
      const text = element.dataset.fillBox ? Number(element.dataset.onSizeSp || 0) : 0;
      const scale = text > 0 ? parseFloat(getComputedStyle(element).fontSize) / inPrint(text) : 1;
      const px = sp => inPrint(sp) * scale;
      const [width_sp, height_sp, depth_sp] = [element.dataset.widthSp, element.dataset.heightSp, element.dataset.depthSp].map(Number);
      const fits = Math.abs(box.width - px(width_sp)) <= 1 && Math.abs(box.height - px(height_sp + depth_sp)) <= 1;
      const margins = element.dataset.marginLeftSp === undefined ? {} :
        {margin_left_sp: Number(element.dataset.marginLeftSp), margin_right_sp: Number(element.dataset.marginRightSp)};
      return {type, width_sp, height_sp, depth_sp, ...(element.dataset.color ? {color: element.dataset.color} : {}), ...margins,
        ...(fits ? {} : {rendered: [box.width, box.height]})};
    }
    if (type === 'reference') return {type, text: element.textContent, label: element.dataset.label, target: linkTarget(element)};
    // A glyph with no character but a name in its symbol font (marvosym's Tumbler).
    return {type, text: element.textContent, ...(element.dataset.glyphName ? {glyph_name: element.dataset.glyphName} : {})};
  };
  // An opaque computed colour as #rrggbb, any other as the browser gives it.
  const hexColor = color => {
    const parts = color.match(/^rgb\((\d+), (\d+), (\d+)\)$/);
    return parts ? '#' + parts.slice(1).map(v => Number(v).toString(16).padStart(2, '0')).join('') : color;
  };
  const span = element => {
    // A linked image (the ORCID logo) is its image inside the link: the wrapper adds the link only.
    const shown = element.dataset.kind === 'linked' ? element.querySelector(':scope > a > img[data-kind="image"]') : element;
    const result = bareSpan(shown);
    if (element.dataset.externalLinkId) result.external_link = element.dataset.externalLinkId;
    if (element.dataset.textStyle) result.style = JSON.parse(element.dataset.textStyle);
    // A decorated span reads back as its decoration only when the browser paints that line
    // (underline, or line-through for a strike; decision 134); an unpainted one reads as such.
    if (element.dataset.decoration) {
      const line = {underline: 'underline', strike: 'line-through'}[element.dataset.decoration];
      const painted = getComputedStyle(element).textDecorationLine.split(' ');
      result.decoration = line && painted.includes(line) ? element.dataset.decoration : 'unpainted ' + element.dataset.decoration;
    }
    // A script span ("super" or "sub") reads back as such only when the browser aligns it.
    if (element.dataset.script) {
      const raised = getComputedStyle(element).verticalAlign === element.dataset.script;
      result.script = raised ? element.dataset.script : 'unraised ' + element.dataset.script;
    }
    // The break between two lines of one heading (decision 126).
    if (element.hasAttribute('data-line-break')) result.line_break = true;
    // The end of a box printed beside the next one, when both stand in a box of their own.
    if (element.hasAttribute('data-box-end')) result.box_end = element.parentElement.dataset.join === 'box' && element.parentElement.nextElementSibling?.dataset.join === 'box';
    // The span's language (plan accessibility 7.3) and text the author hid, hidden from screen
    // readers too (8.2, decision 1).
    if (element.hasAttribute('lang')) result.lang = element.getAttribute('lang');
    if (element.hasAttribute('aria-hidden')) result.aria_hidden = element.getAttribute('aria-hidden');
    // An inline fill color, as #rrggbb: the computed value of the declared one (a theme custom
    // property resolves to the ink itself in the light theme the checks measure).
    const fill = element.style.color ? getComputedStyle(element).color.match(/^rgb\((\d+), (\d+), (\d+)\)$/) : null;
    if (fill && (result.type === 'text' || result.type === 'reference' || result.type === 'math')) result.color = '#' + fill.slice(1).map(v => Number(v).toString(16).padStart(2, '0')).join('');
    // The author's fill the span paints itself (data-fill-box), as the browser computes it.
    if (element.dataset.fillBox && result.type !== 'rule') result.ground = hexColor(getComputedStyle(element).backgroundColor);
    for (const field of ['citation','citation_link','bibliography_entry']) {
      const value = (element.closest('a[data-citation-run]') || element).getAttribute('data-' + field.replaceAll('_','-'));
      if (value !== null) result[field] = Number(value);
    }
    return result;
  };
  const pageBreak = e => e.getAttribute('role') === 'doc-pagebreak';
  // A text piece cut after a formula's punctuation (data-join-cont) is part of the span before it: its text joins that span's.
  // A nowrap wrapper (data-join) is no span either, nor is the one link around the pieces of a
  // citation link (data-citation-run): their children are the list's.
  // A line of an algorithm (data-program-line) and its number (data-program-number) are boxes around the list's own spans,
  // and the piece of a block's bar beside it (data-program-bar) is an empty box. The level a listener hears before a line
  // (data-program-level) is clipped text of the page's own; PaperAlgorithmBrowser judges what it says.
  const barPiece = c => c.matches('.program [data-program-bar]') && !c.childNodes.length;
  const levelPiece = c => c.matches('.program [data-program-level]') && !c.children.length && /^level [1-9][0-9]*: $/.test(c.textContent) &&
    getComputedStyle(c).clipPath === 'inset(50%)' && getComputedStyle(c).position === 'absolute';
  const programBox = c => c.matches('.program > [data-program-line], .program [data-program-number]');
  const unwrapped = c => barPiece(c) || levelPiece(c) ? [] :
    c.matches('[data-join], a[data-citation-run], a[data-reference-run], a[data-web-run], a[data-contents-link]') || programBox(c) ? [...c.children].flatMap(unwrapped) : [c];
  const spanList = elements => elements.flatMap(c => c.classList.contains('table-scroll') ? [...c.children] : unwrapped(c)).reduce((out, c) => {
    const part = span(c), last = out[out.length - 1];
    if (c.hasAttribute('data-join-cont') && last) {
      last.text += c.textContent;
      if (part.ground !== last.ground) last.ground = 'mixed';
    } else out.push(part);
    return out;
  }, []);
  // A bibliography entry's back-link run (data-citation-backlinks) is page decoration after the
  // block's text, not document content: its children are no spans of the block. It must end its
  // block and hold only doc-backlink anchors naming citation link anchors.
  const backlinkRuns = [...document.querySelectorAll('main [data-citation-backlinks]')];
  const validBacklinkRun = run => run.parentElement?.matches('main [data-block]') && run.parentElement.lastElementChild === run &&
    run.children.length > 0 && [...run.children].every(a => a.matches('a[data-citation-backref][role="doc-backlink"][href^="#cite-"]') &&
      a.getAttribute('aria-label') !== null);
  if (!backlinkRuns.every(validBacklinkRun)) throw new Error('Invalid citation back-link run');
  // The run stands behind the whole entry: in the last paragraph of its item of the list of references, whose paragraphs all
  // print the same entry; the citations lead to the first of them. An entry that is no item is one block.
  const backlinkEntry = run => {
    const block = run.parentElement, item = block.closest('[role="listitem"]');
    if (!item) return block.id;
    const own = [...item.querySelectorAll('[data-block="paragraph"]')];
    const entries = new Set(own.map(p => p.querySelector('[data-bibliography-entry]')?.dataset.bibliographyEntry ?? ''));
    if (own.at(-1) !== block || (own.length > 1 && (entries.size > 1 || entries.has('')))) throw new Error('Citation back links inside their entry');
    return own[0].id;
  };
  // The term of a description item is the label of the item's first block (decision 214): its spans are the first of the block's content.
  // An item without a label has an empty term, hidden.
  const terms = [...document.querySelectorAll('main dt.description-term:not([data-cell-block])')];
  const validTerm = t => t.nextElementSibling?.matches('dd.description-body') && (t.getAttribute('aria-hidden') === 'true' ? !t.childNodes.length :
    !t.hasAttribute('aria-hidden') && t.textContent.trim() !== '' && t.nextElementSibling.querySelector(':scope > p[data-block="paragraph"]'));
  if (!terms.every(validTerm)) throw new Error('Invalid term of a description item');
  const parts = e => [...(e.matches('dt.description-term:not([aria-hidden], [data-cell-block]) + dd > p[data-block]:first-of-type') ? e.parentElement.previousElementSibling.children : []), ...e.children];
  const blocks = [...document.querySelectorAll('main [data-block]')].map(e => ({id: e.id, type: e.dataset.block,
    content: spanList(parts(e).flatMap(c => c.classList.contains('runin-heading') ? [...c.children] : [c]).filter(c => !c.hasAttribute('data-citation-backlinks')))}));
  // A figure's long description (decision 110) follows the block that holds the figure; it is no
  // node of the document.
  // A bibliography run's wrapper (decision 111) is no node of the document: its children are the
  // parent's, in their order. So are the unnamed <pre> runs of a listing split by a float (code.go, code-split).
  // Nor is a dividing rule the PDF prints between two blocks (rule_after of the block before it).
  // The elements a child stands for: those inside a wrapper the document does not have.
  const wrapper = 'div[role="doc-bibliography"], div[role="list"], div[role="listitem"], div.box-row:not([id]), div.panel:not([id]), h1.hand-title-lines:not([id]), .code-split > pre.code:not([id]), dd.description-body:not([id])';
  const within = c => c.matches(wrapper) ? [...c.children].flatMap(within) : [c];
  const structures = [...document.querySelectorAll('main [data-structure]')].map(e => ({id: e.id, type: e.dataset.structure,
    children: [...e.children].flatMap(within)
      .filter(c => c.dataset.kind !== 'long-description' && !pageBreak(c) &&
        !c.matches('dt.description-term:not([id]), hr.printed-rule[role="presentation"]:not([id])')).map(c => c.id)}));
  const math = [...document.querySelectorAll('main math')].map(e => {
    const result = {id: e.id, tree: tree(e), rows: [...e.querySelectorAll('mtr[id]')].map(r => r.id)};
    const links = [...e.parentElement.querySelectorAll(':scope > a[data-math-reference]')];
    if (links.length) result.cellLinks = links.map(a => ({
      href: '#' + linkTarget(a), text: a.textContent, label: a.getAttribute('aria-label'),
      focusable: a.tabIndex === 0 && visible(a) && !a.closest('[hidden], [inert], [aria-hidden="true"]')
    }));
    return result;
  });
  // Citation link anchors are derived from the citation graph (cite-<link>, or cite-<citation>-<place> for one TeX
  // made no link of), not document node ids:
  // the page check compares document ids, so validate their ids here and leave them out of the list.
  const ids = [...document.querySelectorAll('[id]')].filter(e => !pageBreak(e)).filter(e => !e.matches('a[data-citation-link], a[data-citation-entry]')).map(e => e.id);
  const anchors = [...document.querySelectorAll('[id]')].filter(e => e.matches('a[data-citation-link], a[data-citation-entry]'));
  const anchorId = e => e.dataset.citationLink === undefined ? /^cite-\d+-\d+$/.test(e.id) : e.id === 'cite-' + e.dataset.citationLink;
  if (!anchors.every(anchorId)) throw new Error('Invalid or duplicated citation link anchor');
  const seen = new Set();
  for (const id of [...ids, ...anchors.map(e => e.id)]) {
    if (seen.has(id)) throw new Error(anchors.some(e => e.id === id) ? 'Invalid or duplicated citation link anchor' : 'Duplicated id on the page: ' + id);
    seen.add(id);
  }
  // A citation link in the text is exactly one of: the link's anchor (its id), a later piece of
  // the link (data-citation-cont) or a repeated copy (data-citation-copy), so a link that lost its
  // id is not taken for either. A later piece needs the link's anchor, cite-N, earlier in the
  // document; whatever else stands between them (a line break, a paragraph's end) is the label's.
  const anchored = e => {
    const anchor = document.getElementById('cite-' + e.dataset.citationLink);
    return !!anchor && anchor.matches('main a[data-citation-link]') && anchor.dataset.citationLink === e.dataset.citationLink &&
      !!(anchor.compareDocumentPosition(e) & Node.DOCUMENT_POSITION_FOLLOWING);
  };
  // A repeated copy leads and reads as a piece of its own link: same target, same name. A link
  // cited in no piece of the text (only in a contents entry) has nothing to compare with.
  const copies = e => {
    const originals = [...document.querySelectorAll('main a[data-citation-link="' + e.dataset.citationLink + '"]')]
      .filter(o => !o.hasAttribute('data-citation-copy'));
    return !originals.length || originals.some(o => o.getAttribute('href') === e.getAttribute('href') &&
      o.getAttribute('aria-label') === e.getAttribute('aria-label'));
  };
  for (const e of document.querySelectorAll('main a[data-citation-link]')) {
    const places = ['id', 'data-citation-cont', 'data-citation-copy'].filter(name => e.hasAttribute(name));
    if (places.length !== 1) throw new Error('Citation link needs exactly one of an anchor id, the continuation mark and the copy mark');
    if (places[0] === 'data-citation-cont' && !anchored(e)) throw new Error('Citation link continuation without its anchor before it');
    if (places[0] === 'data-citation-copy' && !copies(e)) throw new Error('Citation link copy differs from its link');
  }
  // One link for one run of pieces: a link's <a> never directly follows another <a> of the same
  // link, through a nowrap wrapper or not, and a run's <a> holds two or more plain spans that
  // leave the citation identities to it.
  const previous = e => {
    let p = e.previousElementSibling || (e.parentElement.matches('[data-join]') ? e.parentElement.previousElementSibling : null);
    while (p?.matches('[data-join]')) p = p.lastElementChild;
    return p;
  };
  for (const e of document.querySelectorAll('main a[data-citation-link]')) {
    if (previous(e)?.matches(`a[data-citation-link="${e.dataset.citationLink}"]`)) throw new Error('Citation link written as adjacent links');
  }
  const plainPiece = c => c.matches('span[data-kind]') &&
    !['data-citation', 'data-citation-link', 'data-bibliography-entry'].some(name => c.hasAttribute(name));
  for (const e of document.querySelectorAll('main [data-citation-run]')) {
    if (!e.matches('a[data-citation-link]') || e.children.length < 2 || ![...e.children].every(plainPiece) ||
        e.querySelector('a, [tabindex]')) throw new Error('Invalid citation link run');
  }
  // A reference link's run holds two or more plain spans of its own label, and the blank text between two of them.
  for (const e of document.querySelectorAll('main [data-reference-run]')) {
    const piece = c => c.matches('span[data-kind]') && (c.dataset.label ?? c.dataset.referenceLabel) === e.dataset.label;
    const gap = c => c.matches('span[data-kind="text"]') && !c.textContent.trim() &&
      !!c.previousElementSibling && !!c.nextElementSibling && piece(c.previousElementSibling) && piece(c.nextElementSibling);
    if (!e.matches('a[data-label][href^="#"][aria-label]') || e.children.length < 2 || ![...e.children].every(c => piece(c) || gap(c)) ||
        e.querySelector('a, [tabindex]')) throw new Error('Invalid reference link run');
  }
  // An entry of the printed contents is a link around the plain spans that open its paragraph. The heading it leads to may stand
  // in another chapter's file: the page returns its entries and its headings, the elements around each with an id included, and
  // the whole inventory's comparison (Go verifyContentsLinks) pairs them. Spaces, capitals and closing periods are the class's
  // own in each of the two; the page number may stand in the same span.
  const words = e => {
    const copy = e.cloneNode(true);
    copy.querySelectorAll('annotation, [data-link-name]').forEach(part => part.remove());
    return copy.textContent.replace(/\s+/g, ' ').trim();
  };
  const entry = text => text.replace(/[.·…]+(?=\s|$)/g, '').replace(/\s/g, '').toLowerCase();
  // Every formula of an entry says its words, clipped beside it: the link is named by them.
  const named = math => math.parentElement.matches('span[aria-hidden="true"]') && math.parentElement.nextElementSibling?.matches('[data-link-name]') &&
    !!math.parentElement.nextElementSibling.textContent.trim();
  const contentsLinks = [...document.querySelectorAll('main a[data-contents-link]')].map(e => {
    if (!e.parentElement.matches('p[data-block="paragraph"]') || e.previousSibling || e.querySelector('a, [tabindex]') ||
        ![...e.children].every(c => c.matches('[data-kind], [data-join]')) ||
        ![...e.querySelectorAll('math')].every(named)) throw new Error('Invalid link of a contents entry');
    const text = words(e);
    return {href: e.getAttribute('href'), words: [text, text.replace(/\s+([0-9]{1,4}|[ivxlcdm]{1,7})$/, '')].map(entry)};
  });
  const contentsTitles = [...document.querySelectorAll('main :is(h1, h2, h3, h4, h5, h6, .runin-heading)')].map(e => {
    const places = [];
    for (let at = e; at && !at.matches('main'); at = at.parentElement) if (at.id) places.push('#' + at.id);
    // A chapter also has its words without the one before its number, which the contents leave out: "Chapter 1 Real Numbers".
    const after = words(e).match(/^\p{L}+\s+((?:\d+|[A-Z]|[IVXLCDM]+)[.:]?\s+\S.*)$/u);
    return {words: entry(words(e)), after: after ? entry(after[1]) : '', places};
  });
  // A formula in a sentence or a cell is as large as the text beside it, the larger of the text before and after it, or the
  // smaller one where the document records that size (the page marks it, and Go verifySmallFormulas compares); the number
  // of a line of a program is set in a size of its own.
  const smallFormulas = [...document.querySelectorAll('main [data-text-size]')].map(e => e.querySelector(':scope > math, :scope > span[aria-hidden] > math')?.id ?? '');
  const betweenSizes = [];
  const lines = new Map();
  // The room filled between a title and its page number: what stands at the other edge of the line is not beside.
  const gap = e => e.dataset.kind === 'text' && !e.dataset.textStyle;
  for (const e of document.querySelectorAll('main [data-kind="text"]:not([data-script]), main span[data-kind="math"]')) {
    if (gap(e) && e.textContent !== '  ') continue;
    if (e.closest('.display_math, [data-font-size-sp], [data-program-number]')) continue;
    const line = e.closest('[data-cell-content], .code-line, p, h1, h2, h3, h4, h5, h6, figcaption, caption, li, div');
    if (lines.has(line)) lines.get(line).push(e); else lines.set(line, [e]);
  }
  // The sizes of the last and the next one of a kind around each piece of a line, read in one walk to either side.
  const sizesAround = (line, kind, gaps) => {
    const size = e => e ? parseFloat(getComputedStyle(e).fontSize) : 0;
    const walk = pieces => { let last = 0; return pieces.map(e => { const found = last; if (gap(e)) last = gaps ? 0 : last; else if (kind(e)) last = size(e); return found; }); };
    const before = walk(line), after = walk([...line].reverse()).reverse();
    return index => [before[index], after[index]];
  };
  for (const line of lines.values()) {
    if (!line.some(e => e.dataset.kind === 'math') || !line.some(e => e.dataset.kind === 'text' && !gap(e))) continue;
    const size = e => e ? parseFloat(getComputedStyle(e).fontSize) : 0, text = e => e.dataset.kind === 'text';
    const words = c => text(c) && c.textContent.trim(), around = [sizesAround(line, words, true), sizesAround(line, words), sizesAround(line, text)];
    line.forEach((e, index) => {
      if (text(e)) return;
      // A space has no letters: it counts only where no words stand on either side.
      const sizes = around.map(sides => sides(index)).find(sides => sides.some(Boolean)) ?? [0, 0];
      if (!e.dataset.textSize && sizes[0] && sizes[1] && Math.abs(sizes[0] - sizes[1]) > 0.02) betweenSizes.push(e.querySelector(':scope > math, :scope > span[aria-hidden] > math')?.id ?? '');
      const beside = e.dataset.textSize === 'smaller' ? Math.min(...sizes) : Math.max(...sizes);
      if (!beside && e.hasAttribute('data-text-size')) throw new Error('A smaller formula has text on one side only');
      if (beside && Math.abs(size(e) - beside) > 0.02) throw new Error(`A formula of ${size(e)} px beside text of ${beside} px`);
    });
  }
  // A paragraph the document has on the line right behind the one before it (close: the lines of an address) stands there on the page:
  // no room between the two, which collapses out of their margins.
  const closeLines = [...document.querySelectorAll('main :is(p, .hand-title)[data-close]')].map(e => {
    let before = e.previousElementSibling;
    while (before && pageBreak(before)) before = before.previousElementSibling;
    if (!before && e.parentElement.hasAttribute('data-split-continued')) return e.id; // the other is on a page before, in a book
    if (!before?.matches(':is(p, .hand-title)[data-block="paragraph"], h1.hand-title-lines')) throw new Error('A close paragraph behind no paragraph');
    const room = e.getBoundingClientRect().top - before.getBoundingClientRect().bottom;
    if (Math.abs(room) > 0.5) throw new Error(`A close paragraph ${room} px below the one before it`);
    return e.id;
  });
  // The boxes the page draws around blocks (panel: a shaded paragraph, a tcolorbox): the blocks in each, its ground and its frame as the
  // browser computes them, and the ground of its titles. No block stands out of its box.
  const panels = [...document.querySelectorAll('main div.panel')].map(e => {
    const style = getComputedStyle(e), box = e.getBoundingClientRect(), blocks = [...e.children].flatMap(within).filter(c => c.id && !pageBreak(c));
    const ground = shown => shown.backgroundColor === 'rgba(0, 0, 0, 0)' ? '' : hexColor(shown.backgroundColor);
    const out = blocks.find(c => { const own = c.getBoundingClientRect(); return own.left < box.left - 0.5 || own.right > box.right + 0.5 || own.top < box.top - 0.5 || own.bottom > box.bottom + 0.5; });
    if (out) throw new Error(`A block stands out of its box: ${out.id}`);
    const lined = side => parseFloat(style[`border${side}Width`]) > 0 && style[`border${side}Style`] === 'solid';
    const sides = lined('Left') && lined('Right') && !lined('Top') && !lined('Bottom');
    return {blocks: blocks.map(c => c.id), fill: ground(style), line: sides || lined('Top') ? hexColor(style.borderLeftColor) : '', sides,
      titles: blocks.filter(c => c.hasAttribute('data-panel-title')).map(c => [c.id, ground(getComputedStyle(c)) || ground(style)])};
  });
  // A citation link a reader can reach has a name (WCAG 4.1.2): its own, or what it shows outside
  // hidden content. A run whose pieces are all hidden is itself hidden and out of the Tab order.
  const unreachable = e => e.getAttribute('tabindex') === '-1' && !!e.closest('[aria-hidden="true"], [hidden], [inert]');
  const exposedText = node => {
    if (node.nodeType === Node.TEXT_NODE) return node.textContent;
    if (node.nodeType !== Node.ELEMENT_NODE || node.getAttribute('aria-hidden') === 'true' || node.localName === 'annotation') return '';
    return node.getAttribute('aria-label') ?? node.getAttribute('alt') ?? [...node.childNodes].map(exposedText).join('');
  };
  for (const e of document.querySelectorAll('main a[data-citation-link]')) {
    if (unreachable(e)) continue;
    const hiddenRun = e.hasAttribute('data-citation-run') && [...e.children].every(c => c.getAttribute('aria-hidden') === 'true');
    const name = e.getAttribute('aria-label') ?? [...e.childNodes].map(exposedText).join('');
    if (hiddenRun || !name.trim()) throw new Error('Focusable citation link without an accessible name');
  }
  // The whole inventory's citation comparison (Go verifyCitationBacklinks, Ruby
  // CitationBacklinks) pairs each entry's back links with its citing anchors in document
  // order, so the page returns both as flat lists in document order for the inventory merge to join.
  const citationAnchors = anchors.map(a => ({id: a.id, entry: a.getAttribute('href')}));
  const citationBacklinks = backlinkRuns.flatMap(run => [...run.children].map(a => ({
    entry: '#' + backlinkEntry(run), href: a.getAttribute('href')})));
  // The print pages' markers (plan accessibility A8): no node of the document, checked on their own.
  const pageBreaks = [...document.querySelectorAll('[role="doc-pagebreak"]')].map(e => {
    const box = e.getBoundingClientRect();
    return {id: e.id, label: e.getAttribute('aria-label'), empty: e.childNodes.length === 0, main: !!e.closest('main'),
      flow: getComputedStyle(e).position === 'absolute', size: Math.max(box.width, box.height)};
  });
  // The addresses of the first page's notices are checked by themselves (paper_frontmatter_browser.rb).
  // A link to the web printed in pieces counts as its pieces, which the document lists one by one.
  const links = [...document.querySelectorAll('a')].filter(e => !e.matches('.print-notices a[href^="http"]'))
    .flatMap(e => e.hasAttribute('data-web-run') ? [...e.children].filter(c => c.dataset.webPiece).map(() => e) : [e]);
  const brokenLinks = links.filter(e => !e.getAttribute('href').startsWith('#') || !document.getElementById(e.getAttribute('href').slice(1))).length;
  const fractions = [...document.querySelectorAll('mfrac')].map(e => {
    const [a, b] = [...e.children].map(c => c.getBoundingClientRect());
    return !!a && !!b && a.top < b.top && a.bottom <= b.top + 2;
  });
  // The stroke of \cancel is a gradient from corner to corner, in the struck part's own colour; the arrow of \cancelto
  // has before it the triangle of its head in the upper right corner.
  const strokes = [...document.querySelectorAll('main menclose')].map(e => {
    const [style, box] = [getComputedStyle(e), e.getBoundingClientRect()], stroke = n => e.getAttribute('notation').split(' ').includes(n);
    const lines = style.backgroundImage.split('linear-gradient(').slice(1).map(l => l.startsWith('to right bottom,') ? 'rise' : l.startsWith('to right top,') ? 'fall' : l.startsWith('to left bottom,') ? 'head' : '');
    const arrow = stroke('northeastarrow'), head = style.backgroundPosition.startsWith('100% 0%') && parseFloat(style.backgroundSize) > 0;
    const wanted = [...(arrow ? ['head', 'rise'] : []), ...(stroke('updiagonalstrike') ? ['rise'] : []), ...(stroke('downdiagonalstrike') ? ['fall'] : [])];
    return wanted.length > 0 && lines.join() === wanted.join() && (!arrow || head) && style.backgroundImage.includes(style.color) && style.printColorAdjust === 'exact' &&
      box.width > 0 && box.height > 0;
  });
  const rowLinks = [...document.querySelectorAll('a[data-row-target]')].map(a => ({row: a.dataset.rowTarget, href: a.getAttribute('href')}));
  // A display a link to its row may name: a keyboard focus target holding that one row. A display
  // wider than its column is one as the page script leaves it: a scrollable, named group (tabindex 0).
  const focusTarget = display => display.getAttribute('tabindex') === '-1' || display.getAttribute('tabindex') === '0' &&
    display.getAttribute('role') === 'group' && display.getAttribute('aria-label')?.endsWith(', scrollable') &&
    (display.scrollWidth > display.clientWidth || display.scrollHeight > display.clientHeight);
  const rowDisplays = [...document.querySelectorAll('.display_math[id]')].filter(focusTarget).flatMap(display => {
    const rows = display.querySelectorAll('mtr[id]');
    return rows.length === 1 ? [{row: rows[0].id, href: '#' + display.id}] : [];
  });
  return {blocks, structures, math, ids, pageBreaks, citationAnchors, citationBacklinks, contentsLinks, contentsTitles, smallFormulas, betweenSizes, closeLines, panels, rowLinks, rowDisplays, brokenLinks, fractions, strokes,
    // Hidden content is content that does not show. An element showing through a descendant
    // (a zero-width TeX box: <mpadded width="0">) is visible; a blank one (an empty paragraph,
    // a blank symbol) has nothing to show.
    invisible: [...document.querySelectorAll('main [data-block], main math, main mtr[id]')].filter(e =>
      !visible(e) && ![...e.querySelectorAll('*')].some(visible) &&
      !(e.textContent.trim() === '' && !e.querySelector('img, svg, mglyph'))).map(e => e.id),
    mathNamespaces: [...document.querySelectorAll('math, math *')].every(e => e.namespaceURI === 'http://www.w3.org/1998/Math/MathML'),
    nativeMath: CSS.supports('display', 'math'),
    unsafeNodes: document.querySelectorAll('script, iframe, object, embed, img, link, merror, annotation-xml').length,
    resources: performance.getEntriesByType('resource').map(e => e.name),
    scripts: [...document.scripts].map(s => s.getAttribute('src'))};
})()
