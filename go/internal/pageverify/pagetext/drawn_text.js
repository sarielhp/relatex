(numbered => {
  // The words of the page as the browser paints them, for the comparison with print (package pagetext): every run of characters
  // with no space in it, in document order, with its place, its style, whether it can be seen, and what it stands in. A formula
  // ends a word: formulas are compared by themselves (drawn_formulas.js). Nothing is judged here.
  const PARTS = {skip: '.skip-link, header > [role="status"]', pagelinks: '.page-links', contents: 'nav#contents', backlinks: '[data-note-backlinks], [data-citation-backlinks]', theme: '.theme-toggle', described: 'details.long-description', notices: '.print-notices',
    note: '[role="doc-footnote"], [role="doc-endnote"], aside[data-note]', float: 'figure, .figure_float, .table_float, [data-kind="float"]',
    caption: 'figcaption, caption, .float_caption', label: '[data-note-labels]', number: '.display_math > [data-kind="text"], [intent=":equation-label"]',
    headername: '[data-header-name]', pagetotal: '[data-document-page-total]', qed: '[data-name^="qed"]',
    linkname: '[data-link-name]', mathreference: 'a[data-math-reference]', formulamark: '.display_math > [data-kind="note_reference"], [data-kind="math"] + [data-kind="note_reference"]', hidden: '[aria-hidden="true"]'};
  const OVERHANG = 2;
  const BLOCK = /^(block|list-item|table|table-cell|table-row|table-caption|flex|grid|flow-root)$/;
  const root = document.body, words = [], styles = new Map(), inside = new Map();
  const styleOf = element => {
    if (!styles.has(element)) styles.set(element, getComputedStyle(element));
    return styles.get(element);
  };
  const standing = element => {
    if (!element || element === root) return [];
    if (!inside.has(element)) {
      const own = Object.keys(PARTS).filter(name => element.matches(PARTS[name]));
      inside.set(element, [...new Set([...standing(element.parentElement), ...own])]);
    }
    return inside.get(element);
  };
  const block = element => {
    while (element && element !== root && !BLOCK.test(styleOf(element).display)) element = element.parentElement;
    return element;
  };
  const transparent = colour => /^(transparent|rgba\([^)]*,\s*0\))$/.test(colour);
  // Whether the style of the text or of a box around it paints nothing of it.
  const unseen = element => {
    const style = styleOf(element);
    if (style.visibility !== 'visible' || transparent(style.color) || parseFloat(style.fontSize) < 2) return true;
    for (let box = element; box && box !== root; box = box.parentElement) {
      if (styleOf(box).opacity === '0') return true;
    }
    return false;
  };
  // The large first letter of a paragraph: the letter of the text has no size, and the box around it draws the same letter beside the lines.
  // Only a drawn letter that is seen and is that very letter shows it.
  const drawnBeside = element => {
    const box = element.parentElement;
    if (!box || box === root || styleOf(element).fontSize !== '0px' || box.childNodes.length !== 1) return false;
    const drawn = getComputedStyle(box, '::before'), letter = element.textContent;
    return /^\p{P}?\p{L}$/u.test(letter) && drawn.content.replace(/ \/ ""$/, '') === JSON.stringify(letter) && drawn.float !== 'none' &&
      drawn.display !== 'none' && drawn.visibility === 'visible' && drawn.opacity !== '0' && !transparent(drawn.color) && parseFloat(drawn.fontSize) >= 2 && !unseen(box);
  };
  const onPage = box => ({left: box.left + window.scrollX, right: box.right + window.scrollX, top: box.top + window.scrollY,
    bottom: box.bottom + window.scrollY});
  const meets = (one, other, by) => Math.min(one.right, other.right) - Math.max(one.left, other.left) >= by &&
    Math.min(one.bottom, other.bottom) - Math.max(one.top, other.top) >= by;
  // The boxes that cut off what stands outside them: a box that scrolls shows it when scrolled, but nothing that lies before its start.
  const clips = new Map();
  const clip = element => {
    if (!element || element === root) return [];
    if (!clips.has(element)) {
      const style = styleOf(element), outer = clip(element.parentElement);
      const cut = /hidden|clip/.test(style.overflowX + style.overflowY) || style.clipPath !== 'none';
      const box = onPage(element.getBoundingClientRect());
      const start = !cut && /auto|scroll/.test(style.overflowX) ? [{left: box.left - element.scrollLeft, right: Infinity, top: -Infinity, bottom: Infinity}] : [];
      clips.set(element, cut ? [...outer, box] : [...outer, ...start]);
    }
    return clips.get(element);
  };
  // Cut off: more of it outside the box than a letter reaches beyond its own room.
  const cutOff = (element, box) => clip(element).some(view =>
    !meets(view, box, 1) || view.left - box.left > OVERHANG || box.right - view.right > OVERHANG);
  let word = null, last = null;
  const close = () => {
    if (word) words.push(word);
    word = null;
  };
  const round = value => Math.round(value * 10) / 10;
  const looks = element => {
    const style = styleOf(element);
    return {element, bold: parseInt(style.fontWeight, 10) >= 600, slanted: style.fontStyle !== 'normal', family: style.fontFamily,
      caps: style.fontVariantCaps, color: style.color, size: parseFloat(style.fontSize), transform: style.textTransform, unseen: unseen(element)};
  };
  const begin = (node, offset) => {
    const element = node.parentElement, beside = drawnBeside(element);
    word = {text: '', node, start: offset, end: offset + 1, endNode: node, ...looks(beside ? element.parentElement : element), in: standing(element), beside, drawnBy: beside ? element.parentElement : null};
  };
  const text = node => {
    const own = block(node.parentElement);
    if (own !== last) close();
    last = own;
    for (let at = 0; at < node.data.length; at++) {
      const char = node.data[at];
      if (/[\s\u00a0\u2000-\u200b\u202f\u205f\u2060-\u2064\ufeff]/.test(char)) { close(); continue; }
      if (char === '\u00ad') continue;
      if (word && word.element !== node.parentElement && word.in.join() !== standing(node.parentElement).join()) close();
      if (!word) begin(node, at);
      // The rest of the word says how it looks: "ue" behind the large D.
      else if (word.beside && !drawnBeside(node.parentElement)) Object.assign(word, looks(node.parentElement), {beside: false});
      word.text += char;
      word.endNode = node;
      word.end = at + 1;
    }
  };
  // Of a formula only the equation numbers set in it are words here.
  const formula = math => {
    close();
    // A formula that the page sets where the print has no formula (an isotope's number) is words.
    if (!numbered.has(math.id)) {
      walk(math.querySelector('semantics > :first-child') || math);
      close();
      return;
    }
    for (const label of math.querySelectorAll('[intent=":equation-label"]')) {
      walk(label);
      close();
    }
  };
  const walk = element => {
    for (const child of element.childNodes) {
      if (child.nodeType === Node.TEXT_NODE) text(child);
      else if (child.nodeType !== Node.ELEMENT_NODE) continue;
      else if (/^(script|style|template|noscript)$/.test(child.localName)) continue;
      else if (child.localName === 'math') formula(child);
      else if (child.localName === 'svg') close();
      else {
        if (child.localName === 'br' || child.localName === 'img') close();
        walk(child);
      }
    }
  };
  walk(root);
  close();
  // Whether an element paints at a point: a picture, a ground, or a text of its own there. The box of a table's cell lies
  // over a word that stands out of the cell before it and shows it.
  const paintsAt = (element, across, down) => {
    const style = styleOf(element);
    if (/^(img|svg|canvas|video)$/.test(element.localName) || element.closest('svg') || !transparent(style.backgroundColor) || style.backgroundImage !== 'none') return true;
    const range = document.createRange();
    return [...element.childNodes].some(node => {
      if (node.nodeType !== Node.TEXT_NODE || !node.data.trim()) return false;
      range.selectNodeContents(node);
      return [...range.getClientRects()].some(box => box.left <= across && across <= box.right && box.top <= down && down <= box.bottom);
    });
  };
  // Whether another box is painted over the middle of the word.
  const covered = (element, box) => {
    const across = box.left + box.width / 2;
    if (across < 0 || across >= document.documentElement.clientWidth) return false;
    let down = box.top + box.height / 2;
    if (down < 0 || down >= window.innerHeight) {
      // The window goes no further than the end of the page.
      const from = window.scrollY;
      window.scrollBy(0, down - window.innerHeight / 2);
      down -= window.scrollY - from;
    }
    const top = document.elementFromPoint(across, down);
    // The box of a formula lies over its neighbours without painting on them.
    if (!top || element.contains(top) || top.contains(element) || top.closest('math')) return false;
    for (let own = top; own && !own.contains(element); own = own.parentElement) if (paintsAt(own, across, down)) return true;
    return false;
  };
  // Asking what lies on top of a word costs a walk of the page, so it is asked only where another box reaches the word: a
  // picture, a table's cell, a box with a ground or one that is placed, or where the word stands out of its own block.
  const BAND = 200, bands = new Map();
  for (const element of root.querySelectorAll('*')) {
    if (element.closest('math') && element.localName !== 'math') continue;
    const style = styleOf(element);
    if (!/^(img|svg|canvas|video|td|th)$/.test(element.localName) && style.position === 'static' && transparent(style.backgroundColor) &&
      style.backgroundImage === 'none') continue;
    const box = onPage(element.getBoundingClientRect());
    for (let band = Math.floor(box.top / BAND); band <= Math.floor(box.bottom / BAND); band++) {
      if (!bands.has(band)) bands.set(band, []);
      bands.get(band).push([element, box]);
    }
  }
  const reached = (element, box) => {
    const own = block(element);
    if (own && own !== root) {
      const room = onPage(own.getBoundingClientRect());
      if (box.left < room.left - 1 || box.right > room.right + 1) return true;
    }
    return (bands.get(Math.floor((box.top + box.bottom) / 2 / BAND)) || []).some(([other, there]) =>
      !other.contains(element) && !element.contains(other) && meets(there, box, 1));
  };
  const scroller = element => {
    for (let box = element; box && box !== root; box = box.parentElement) {
      if (/auto|scroll/.test(styleOf(box).overflowX)) return box;
    }
    return null;
  };
  // What stands beyond the right edge of a box that scrolls or of the window: a reader sees it only by scrolling, or not at all.
  // One record for each table, display or other box, with the number of boxes in it that cut.
  const reach = element => {
    const range = document.createRange();
    range.selectNodeContents(element);
    const boxes = /^(math|img|svg)$/.test(element.localName) ? [element.getBoundingClientRect()] : [...range.getClientRects()];
    return Math.max(0, ...boxes.filter(box => box.width >= 1).map(box => box.right));
  };
  // The right end of what is painted in a box: its letters, pictures and lines.
  const inked = element => {
    const range = document.createRange(), walker = document.createTreeWalker(element, NodeFilter.SHOW_TEXT);
    let right = -Infinity;
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      if (!node.data.trim() || node.parentElement.closest('annotation, annotation-xml, [data-link-name], [data-header-name]') || unseen(node.parentElement)) continue;
      range.selectNodeContents(node);
      for (const box of range.getClientRects()) if (box.width >= 1) right = Math.max(right, box.right);
    }
    for (const one of element.querySelectorAll('img, svg, canvas, mfrac, msqrt, mroot, mover, munder, munderover')) right = Math.max(right, one.getBoundingClientRect().right);
    return right;
  };
  const beyond = () => {
    const seen = new Map(), spaces = new Map(), width = document.documentElement.clientWidth;
    const outer = (element, selector) => {
      let last = null;
      for (let box = element.closest(selector); box; box = box.parentElement && box.parentElement.closest(selector)) last = box;
      return last;
    };
    const add = (element, by, empty = false) => {
      const table = outer(element, 'table'), display = element.closest('.display_math');
      let top = element;
      while (top.parentElement && !top.parentElement.matches('main, section, body')) top = top.parentElement;
      const key = table || display || top, found = empty ? spaces : seen, box = key.getBoundingClientRect();
      if (!found.has(key)) found.set(key, {where: table || key.querySelector('table') ? 'table' : display ? 'display' : 'text', count: 0, by: 0, empty,
        text: Array.from(key.textContent.replace(/\s+/g, ' ').trim()).slice(0, 100).join(''), left: round(box.left + window.scrollX), top: round(box.top + window.scrollY), height: round(box.height)});
      const one = found.get(key);
      one.count++;
      one.by = Math.max(one.by, round(by));
    };
    for (const element of root.querySelectorAll('main *')) {
      if (element.closest('math') && element.localName !== 'math') continue;
      if (element.closest('[aria-hidden="true"], .skip-link, [data-header-name], [data-link-name]')) continue;
      if (/auto|scroll/.test(styleOf(element).overflowX) && element.scrollWidth > element.clientWidth + OVERHANG) {
        // Space that nobody sees at the end of a formula makes a box scroll too.
        const by = Math.min(element.scrollWidth - element.clientWidth, inked(element) + element.scrollLeft - element.getBoundingClientRect().left - element.clientLeft - element.clientWidth);
        if (by > OVERHANG) add(element, by);
        else add(element, element.scrollWidth - element.clientWidth, true);
      } else if (/^(math|img|svg)$/.test(element.localName) || [...element.childNodes].some(child => child.nodeType === Node.TEXT_NODE && child.data.trim())) {
        // Text that cannot wrap stands beyond its element's own box.
        const right = reach(element);
        if (right - width > OVERHANG && !scroller(element)) add(element, right - width);
      }
    }
    return [...seen.values(), ...spaces.values()];
  };
  // Boxes that draw a slanted line: an SVG line, a sloping gradient or a struck formula.
  const slopes = style => /linear-gradient\(to (top|bottom|left|right) (top|bottom|left|right)/.test(style.backgroundImage);
  // The line of a table's corner cell is drawn before one of its labels.
  const diagonals = () => [...root.querySelectorAll('main *')].filter(element => element.matches('line, menclose[notation*="diagonalstrike"], menclose[notation="northeastarrow"]') ||
    slopes(styleOf(element)) || (element.closest('td, th') && slopes(getComputedStyle(element, '::before')))).length;
  // The links with what stands where they lead. A link the page adds on purpose is marked (additions.rb). The link after a formula stands for the one printed in it.
  const links = () => {
    const added = '.skip-link, .page-links a, [data-note-backlinks] a, [data-citation-backlinks] a';
    // Read once for each element, without copying it: many links lead into large blocks, and copying them took a minute.
    const texts = new Map();
    const shown = element => {
      if (texts.has(element)) return texts.get(element);
      let found = '';
      const add = node => {
        for (const child of node.childNodes) {
          if (child.nodeType === Node.TEXT_NODE) found += child.data;
          else if (child.nodeType === Node.ELEMENT_NODE && !child.matches('annotation, [data-link-name], [data-header-name]')) add(child);
        }
      };
      add(element);
      texts.set(element, found.replace(/\s+/g, ' ').trim());
      return texts.get(element);
    };
    // What a reader finds at the target: its words, with those of the block it stands in when it has next to none of its own, and at a caption
    // those of its float: print leads to the first line below it, "Input: ..." (papers3/0789).
    const target = href => {
      if (!href.startsWith('#')) return null;
      let element = document.getElementById(decodeURIComponent(href.slice(1)));
      if (!element) return '';
      const own = element;
      while (element.parentElement && element !== root && (shown(element).length < 12 || !BLOCK.test(styleOf(element).display))) {
        element = element.parentElement;
      }
      const float = own.closest('figcaption, .figcaption') && own.closest('figure');
      return Array.from(shown(own) + ' ' + (float ? shown(float).slice(0, 1000) + ' ' : '') + shown(element)).slice(0, 3000).join('');
    };
    // The caption of the figure or table a link leads to or into, which may stand far behind its first words.
    const caption = href => {
      const element = href.startsWith('#') && document.getElementById(decodeURIComponent(href.slice(1)));
      const words = element && element.closest('figure')?.querySelector(':scope > figcaption');
      return words ? shown(words).slice(0, 600) : '';
    };
    return [...root.querySelectorAll('a[href]')].map(link => ({text: shown(link), href: link.getAttribute('href'),
      caption: caption(link.getAttribute('href')),
      added: link.matches(added), target: target(link.getAttribute('href'))}));
  };
  const pictures = selector => [...root.querySelectorAll(selector)].map(picture => {
    const box = picture.getBoundingClientRect();
    return {left: round(box.left + window.scrollX), top: round(box.top + window.scrollY), width: round(box.width), height: round(box.height),
      name: picture.getAttribute('src') || picture.id, float: picture.closest('main > figure, section > figure, .document > figure')?.id || ''};
  }).filter(picture => picture.width > 1 && picture.height > 1);
  // The blocks with words of their own: what they stand in, the sides of their room, and the left and right end of each line painted in
  // them.
  const blocks = [], numbers = new Map();
  const numberOf = element => {
    if (!element) return -1;
    if (!numbers.has(element)) {
      numbers.set(element, blocks.length);
      blocks.push(element);
    }
    return numbers.get(element);
  };
  // What a block paints itself, without the blocks in it.
  const ownBoxes = element => {
    const range = document.createRange(), found = [];
    const walkOwn = node => {
      for (const child of node.childNodes) {
        if (child.nodeType === Node.TEXT_NODE && child.data.trim()) {
          range.selectNodeContents(child);
          found.push(...range.getClientRects());
        } else if (child.nodeType !== Node.ELEMENT_NODE || BLOCK.test(styleOf(child).display) && child.localName !== 'math') continue;
        else if (/^(math|img|svg|canvas)$/.test(child.localName)) found.push(child.getBoundingClientRect());
        else if (!unseen(child)) walkOwn(child);
      }
    };
    walkOwn(element);
    return found.filter(box => box.width >= 1 && box.height >= 1);
  };
  // Boxes are on one line when the middle of the lower one lies above the end of the other: a raised mark, a formula of two rows. A mark
  // raised further shares a third of its height with the line (papers4/1014); two lines of a text share nothing.
  const paintedLines = element => {
    const lines = [];
    for (const box of ownBoxes(element).sort((one, other) => one.top + one.bottom - other.top - other.bottom)) {
      const last = lines[lines.length - 1];
      const shared = last ? last.bottom - box.top : 0;
      if (last && (shared > box.height / 2 || shared > Math.min(box.height, last.bottom - last.top) / 3)) {
        last.left = Math.min(last.left, box.left);
        last.right = Math.max(last.right, box.right);
        last.top = Math.min(last.top, box.top);
        last.bottom = Math.max(last.bottom, box.bottom);
      } else lines.push({left: box.left, right: box.right, top: box.top, bottom: box.bottom});
    }
    return lines.map(line => [round(line.left + window.scrollX), round(line.right + window.scrollX)]);
  };
  const readBlock = element => {
    const style = styleOf(element), box = onPage(element.getBoundingClientRect()), side = name => parseFloat(style[name]) || 0;
    return {in: standing(element), heading: !!element.closest('h1, h2, h3, h4, h5, h6, [role="heading"]'), cell: !!element.closest('table'), item: !!element.closest('li, dt, dd'),
      left: round(box.left + side('borderLeftWidth') + side('paddingLeft')), right: round(box.right - side('borderRightWidth') - side('paddingRight')),
      lines: paintedLines(element)};
  };
  // Blocks that the page draws beside each other, each told by the largest word of its first line. The cells of a table are none, and a
  // block that begins with a picture has its first line below it.
  const PART = 0.3;
  const beside = read => {
    const inside = new Map(), pairs = [];
    const areBeside = (one, other) => {
      const over = Math.min(one.bottom, other.bottom) - Math.max(one.top, other.top);
      return other.left >= one.right - 1 && over >= PART * Math.min(one.bottom - one.top, other.bottom - other.top);
    };
    for (const parent of root.querySelectorAll('main *')) {
      if (parent.childElementCount < 2 || parent.closest('math, svg') || /^table/.test(styleOf(parent).display)) continue;
      const own = [...parent.children].filter(child => /^(block|table|flex|grid|flow-root|inline-(block|table|flex))$/.test(styleOf(child).display))
        .map(child => ({child, box: child.getBoundingClientRect()})).filter(({box}) => box.width > 1 && box.height > 1);
      own.slice(1).forEach((two, at) => { if (areBeside(own[at].box, two.box)) pairs.push([own[at].child, two.child]); });
    }
    for (const kid of pairs.flat()) inside.set(kid, []);
    words.forEach((one, index) => {
      for (let box = one.element; box && box !== root; box = box.parentElement) if (inside.has(box) && !read[index].hidden) inside.get(box).push(index);
    });
    const firstOf = kid => {
      const own = inside.get(kid).map(index => ({index, ...read[index]}));
      if (!own.length) return -1;
      const first = own.reduce((one, other) => other.top < one.top ? other : one);
      if ([...kid.querySelectorAll('img, svg')].some(picture => picture.getBoundingClientRect().top + window.scrollY < first.top)) return -1;
      const line = own.filter(word => word.top < first.top + first.size);
      return line.reduce((one, other) => other.size > one.size ? other : one).index;
    };
    return pairs.map(pair => pair.map(firstOf)).filter(pair => !pair.includes(-1));
  };
  const range = document.createRange();
  // Where the drawn first letter of a word stands: before the place of the letter of the text, which has no width.
  const drawnBox = one => {
    range.setStart(one.node, one.start);
    range.setEnd(one.node, one.start + 1);
    const place = range.getClientRects()[0], style = getComputedStyle(one.drawnBy, '::before');
    if (!place) return undefined;
    const width = parseFloat(style.width), right = place.left - parseFloat(style.marginRight);
    return new DOMRect(right - width, place.top + parseFloat(style.marginTop), width, parseFloat(style.height));
  };
  const read = words.map((one, index) => {
    range.setStart(one.node, one.start);
    range.setEnd(one.endNode, one.end);
    const box = one.drawnBy ? drawnBox(one) : range.getClientRects()[0];
    const gone = !box || box.width < 0.5 || box.height < 0.5 || box.right + window.scrollX <= 0 || box.bottom + window.scrollY <= 0;
    const {node, endNode, start, end, unseen, beside: _, drawnBy, ...kept} = one, element = drawnBy || one.element;
    delete kept.element;
    if (drawnBy) kept.initial = drawnBy.textContent;
    const found = {...kept, number: index, block: numberOf(block(element)), hidden: unseen || gone || cutOff(element, onPage(box)), left: box ? round(box.left + window.scrollX) : 0,
      top: box ? round(box.top + window.scrollY) : 0, width: box ? round(box.width) : 0};
    found.covered = !found.hidden && reached(element, onPage(box)) && covered(element, box);
    return found;
  });
  window.scrollTo(0, 0);
  return {words: read, blocks: blocks.map(readBlock), beside: beside(read), beyond: beyond(), pictures: pictures('main img, main svg[data-kind="image"]'), footPictures: pictures('.print-foot img'), diagonals: diagonals(), links: links(), formulas: [...document.querySelectorAll('main math[id]')].map(math => math.id)};
})
