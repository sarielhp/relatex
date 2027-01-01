// The documentation site without JavaScript is whole; this adds the contents of a page, copy buttons and the search.
(() => {
  const main = document.getElementById('main');
  const make = (tag, text, props = {}) => Object.assign(document.createElement(tag), { textContent: text }, props);

  // On a narrow screen the list of all pages starts closed.
  if (matchMedia('(max-width: 52rem)').matches) document.querySelector('.menu')?.removeAttribute('open');

  const heads = [...main.querySelectorAll('h2[id], h3[id]')];
  const toc = document.querySelector('.toc');
  if (toc && heads.length > 2 && !document.body.classList.contains('home')) {
    for (const head of heads) {
      const row = make('li', '');
      row.append(make('a', head.textContent, { href: '#' + head.id, className: head.localName }));
      toc.querySelector('ul').append(row);
    }
    toc.hidden = false;
  }

  for (const table of main.querySelectorAll('table')) {
    const box = make('div', '', { className: 'wide' });
    table.replaceWith(box);
    box.append(table);
    const keys = () => {
      if (box.scrollWidth > box.clientWidth) {
        box.tabIndex = 0;
        box.setAttribute('role', 'region');
        box.setAttribute('aria-label', 'Wide table, scrolls sideways');
      } else for (const name of ['tabindex', 'role', 'aria-label']) box.removeAttribute(name);
    };
    new ResizeObserver(keys).observe(box);
  }

  for (const code of main.querySelectorAll('pre')) {
    const box = make('div', '', { className: 'code' });
    code.replaceWith(box);
    box.append(code);
    if (code.scrollWidth > code.clientWidth) code.tabIndex = 0;
    if (!navigator.clipboard) continue;
    const button = make('button', 'Copy', { type: 'button', className: 'copy' });
    button.addEventListener('click', async () => {
      await navigator.clipboard.writeText(code.innerText.trimEnd());
      button.textContent = 'Copied';
      setTimeout(() => { button.textContent = 'Copy'; }, 2000);
    });
    box.append(button);
  }

  const form = document.querySelector('.search');
  const list = document.getElementById('results');
  const field = form.elements.q;
  let pages;
  const load = async () => {
    if (pages) return pages;
    const rows = await (await fetch(form.dataset.index)).json();
    const parser = new DOMParser();
    pages = rows.flatMap((row) => {
      const body = parser.parseFromString(row.b, 'text/html').body;
      const parts = [{ title: row.t, page: row.t, url: row.u, text: '' }];
      for (const node of body.children) {
        if (/^H[1-4]$/.test(node.tagName) && node.id && node.tagName !== 'H1') {
          parts.push({ title: node.textContent, page: row.t, url: row.u + '#' + node.id, text: '' });
        } else if (node.tagName !== 'H1') parts.at(-1).text += ' ' + node.textContent.replace(/\s+/g, ' ');
      }
      return parts;
    });
    return pages;
  };
  const count = (text, word) => text.toLowerCase().split(word).length - 1;
  // A place counts when it has every word, or any of them.
  const score = (part, words, any) => {
    let sum = 0;
    for (const word of words) {
      const found = 12 * count(part.title, word) + 4 * count(part.page, word) + Math.min(count(part.text, word), 5);
      if (!found && !any) return 0;
      sum += found;
    }
    return sum;
  };
  const snippet = (text, words) => {
    const at = Math.max(0, Math.min(...words.map((word) => text.toLowerCase().indexOf(word)).filter((place) => place >= 0), text.length) - 60);
    const line = make('p', '');
    const cut = (at ? '… ' : '') + text.slice(at, at + 200).trim() + ' …';
    const sign = words.map((word) => word.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('|');
    for (const piece of cut.split(new RegExp(`(${sign})`, 'i'))) {
      line.append(words.includes(piece.toLowerCase()) ? make('mark', piece) : piece);
    }
    return line;
  };
  const show = async (text) => {
    const words = text.toLowerCase().split(/\s+/).filter(Boolean);
    list.replaceChildren();
    const status = document.getElementById('found');
    if (!words.length) { status.textContent = ''; return; }
    const parts = await load();
    const find = (any) => parts.map((part) => [score(part, words, any), part]).filter(([sum]) => sum).sort((a, b) => b[0] - a[0]).slice(0, 25);
    const all = find(false);
    const hits = all.length ? all : find(true);
    const some = hits.length && !all.length ? 'No place has all these words. ' : '';
    status.textContent = hits.length ? `${some}${hits.length === 25 ? 'The first 25' : hits.length} ${hits.length === 1 ? 'place' : 'places'} for “${text}”` : `Nothing found for “${text}”. Try another word, or the list of all pages.`;
    for (const [, part] of hits) {
      const row = make('li', '');
      row.append(make('a', part.title === part.page ? part.title : `${part.page}: ${part.title}`, { href: part.url }), snippet(part.text, words));
      list.append(row);
    }
  };
  if (list) {
    const asked = new URLSearchParams(location.search).get('q') || '';
    field.value = asked;
    show(asked);
    let wait;
    field.addEventListener('input', () => { clearTimeout(wait); wait = setTimeout(() => show(field.value.trim()), 250); });
    form.addEventListener('submit', (event) => {
      event.preventDefault();
      history.replaceState(null, '', '?q=' + encodeURIComponent(field.value));
      show(field.value.trim());
    });
  }
})();
