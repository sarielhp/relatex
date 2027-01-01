// Reference previews for the reading page: hovering or focusing an in-page link (a reference,
// a citation or a footnote mark) shows a card with a copy of its target, the theorem statement,
// equation, caption or bibliography entry. Without this script the links work as plain links.
(() => {
  'use strict';
  // Theme: the system's (prefers-color-scheme) unless the reader chose one with the toggle; the
  // choice is kept in this browser.
  const root = document.documentElement;
  const themeKey = 'relatex-theme';
  const systemLight = window.matchMedia ? window.matchMedia('(prefers-color-scheme: light)') : null;
  const applyTheme = (theme) => {
    if (theme === 'light' || theme === 'dark') root.dataset.theme = theme;
    else delete root.dataset.theme;
  };
  const shownTheme = () => root.dataset.theme || (systemLight && systemLight.matches ? 'light' : 'dark');
  try { applyTheme(localStorage.getItem(themeKey)); } catch (error) { /* no storage: the system's theme */ }
  const toggle = document.createElement('button');
  toggle.type = 'button';
  toggle.className = 'theme-toggle';
  const labelTheme = () => { toggle.textContent = shownTheme() === 'light' ? 'Dark theme' : 'Light theme'; };
  if (systemLight && systemLight.addEventListener) systemLight.addEventListener('change', labelTheme);
  toggle.addEventListener('click', () => {
    const next = shownTheme() === 'light' ? 'dark' : 'light';
    applyTheme(next);
    try { localStorage.setItem(themeKey, next); } catch (error) { /* not kept */ }
    labelTheme();
  });
  labelTheme();
  const header = document.querySelector('body > header');
  if (header) header.append(toggle);
  else {
    const landmark = document.createElement('header');
    landmark.append(toggle);
    document.body.insertBefore(landmark, document.querySelector('main'));
  }

  // A separate chapter number is hidden only in the split version. There
  // the visible title carries the combined name. Keep the original link,
  // and let keyboard reading resume at that title after native navigation.
  for (const heading of document.querySelectorAll('main [data-block="heading"]:not([tabindex])')) {
    if (!heading.closest('[aria-hidden="true" i], [hidden], [inert]')) heading.tabIndex = -1;
  }
  const focusDestination = () => {
    if (document.activeElement !== document.body) return;
    // A row fragment from an earlier export: focus goes to the display holding the row, which a
    // screen reader can follow; links now name the display itself.
    const row = document.querySelector('main .display_math math mtr[id]:target');
    const display = row?.closest('.display_math[tabindex]');
    if (display && !display.closest('[aria-hidden="true" i], [hidden], [inert]')) {
      display.focus({ preventScroll: true });
      return;
    }
    const number = document.querySelector('main [data-split-number][aria-hidden="true"]:target');
    if (!number) return;
    let title = number.nextElementSibling;
    while (title?.matches('hr[role="doc-pagebreak"]')) title = title.nextElementSibling;
    if (title?.matches('[data-block="heading"][aria-label][tabindex="-1"]')) {
      title.focus({ preventScroll: true });
    }
  };
  window.addEventListener('hashchange', focusDestination);
  window.addEventListener('pageshow', () => requestAnimationFrame(focusDestination));
  // A second visit to the current fragment does not emit hashchange.
  document.addEventListener('click', event => {
    const link = event.target.closest('a[href]');
    if (location.hash && link?.getAttribute('href') === location.hash) requestAnimationFrame(focusDestination);
  });

  const card = document.createElement('div');
  // A class, not an id: the page anchors are its document targets alone (the browser check).
  card.className = 'preview-card';
  // A visual copy of an existing destination must not add another note,
  // heading or set of links to the reading and tab orders. The outer box
  // remains available for pointer scrolling.
  card.setAttribute('aria-hidden', 'true');
  card.tabIndex = -1;
  card.hidden = true;
  document.body.append(card);
  let timer = null;
  let shownFor = null;

  // The target of a link: a heading's preview also shows the text that follows it.
  // A chapter file of a split book (decision 081) keeps copies of its links' targets in other
  // files in a template, since a page read from disk cannot fetch another file.
  const copies = document.querySelector('template[data-split-previews]');
  const chapters = new Map();
  if (copies) {
    for (const child of copies.content.children) chapters.set(child.getAttribute('data-preview-for'), child);
  }

  // A fragment on another site may have the same ID, or arbitrary bytes.
  // Only generated book filenames can name a copy in this template.
  const fragmentID = (href) => {
    const hash = href.indexOf('#');
    if (hash < 0 || (hash > 0 && !/^[a-z0-9-]+\.html$/.test(href.slice(0, hash)))) return '';
    try { return decodeURIComponent(href.slice(hash + 1)); } catch { return ''; }
  };
  const copyOf = (link) => {
    const entry = chapters.get(fragmentID(link.getAttribute('href')));
    if (!entry) return null;
    const fragment = document.createDocumentFragment();
    for (const child of entry.children) fragment.append(child.cloneNode(true));
    for (const back of fragment.querySelectorAll('[data-note-backref]')) back.remove();
    return fragment;
  };

  const contentOf = (link) => {
    if (!link.getAttribute('href').startsWith('#')) return copyOf(link);
    const target = document.getElementById(fragmentID(link.getAttribute('href')));
    if (!target) return null;
    const copy = target.cloneNode(true);
    for (const node of [copy, ...copy.querySelectorAll('[id]')]) node.removeAttribute('id');
    for (const back of copy.querySelectorAll('[data-note-backref]')) back.remove();
    if (/^H[1-6]$/.test(target.tagName)) {
      const fragment = document.createDocumentFragment();
      fragment.append(copy);
      let next = target.nextElementSibling;
      for (let count = 0; next && count < 2 && !/^H[1-6]$/.test(next.tagName); count += 1) {
        const following = next.cloneNode(true);
        for (const node of [following, ...following.querySelectorAll('[id]')]) node.removeAttribute('id');
        fragment.append(following);
        next = next.nextElementSibling;
      }
      return fragment;
    }
    return copy;
  };

  const place = (link) => {
    const box = link.getBoundingClientRect();
    const gutter = 8;
    card.style.left = '0px';
    card.style.top = '0px';
    const above = box.top - 6 - gutter;
    const below = window.innerHeight - box.bottom - 6 - gutter;
    // On a short viewport the preview must shrink before it covers the
    // focused link or its ring. Keep the larger available side scrollable.
    card.style.maxHeight = `min(45vh, ${Math.max(0, above, below)}px)`;
    const width = Math.min(card.offsetWidth, window.innerWidth - 2 * gutter);
    let left = box.left + window.scrollX;
    if (left + width > window.scrollX + window.innerWidth - gutter) left = window.scrollX + window.innerWidth - gutter - width;
    left = Math.max(left, window.scrollX + gutter);
    const top = card.offsetHeight <= below || below >= above
      ? box.bottom + window.scrollY + 6
      : box.top + window.scrollY - card.offsetHeight - 6;
    card.style.left = `${left}px`;
    card.style.top = `${top}px`;
  };

  const show = (link) => {
    const content = contentOf(link);
    if (!content) return;
    clearTimeout(timer);
    card.replaceChildren(content);
    for (const child of card.children) child.inert = true;
    card.hidden = false;
    card.scrollTop = 0;
    card.scrollLeft = 0;
    shownFor = link;
    place(link);
  };

  const hide = () => {
    clearTimeout(timer);
    card.hidden = true;
    shownFor = null;
  };

  const schedule = (action, delay) => {
    clearTimeout(timer);
    timer = setTimeout(action, delay);
  };

  const links = [...document.querySelectorAll('main a[href]:not([data-note-backref])')]
    .filter((link) => {
      const href = link.getAttribute('href');
      return href.startsWith('#') || chapters.has(fragmentID(href));
    });
  for (const link of links) {
    link.addEventListener('mouseenter', () => schedule(() => show(link), 150));
    link.addEventListener('mouseleave', () => schedule(hide, 250));
    link.addEventListener('focus', () => show(link));
    link.addEventListener('blur', hide);
  }
  // Moving onto the card keeps it open, so a long statement can be scrolled.
  card.addEventListener('mouseenter', () => clearTimeout(timer));
  card.addEventListener('mouseleave', () => schedule(hide, 250));
  document.addEventListener('keydown', (event) => { if (event.key === 'Escape') hide(); });
  const reposition = () => { if (shownFor) place(shownFor); };
  window.addEventListener('scroll', reposition, { passive: true });
  window.addEventListener('resize', reposition);

  // Going back to where a link was followed puts the focus on that link again, so reading resumes
  // there and not at the top of the page; going forward again focuses the destination. Each history
  // entry gets its place in the visit (kept across the pages of a split book), which tells the two
  // apart, and the entry a link was followed from records the link.
  const placeKey = 'relatex-place';
  let placed = 0;
  const lastPlace = () => {
    try { return Number(sessionStorage.getItem(placeKey)) || placed; } catch (error) { return placed; }
  };
  const atPlace = (at) => {
    placed = at;
    try { sessionStorage.setItem(placeKey, String(at)); } catch (error) { /* this page's own count */ }
  };
  // The page's links; a preview's copies are not among them.
  const pageLinks = () => [...document.querySelectorAll('a[href]')].filter(link => !link.closest('.preview-card'));
  const focusKeepingScroll = (element, options) => {
    if (!element || element.closest('[aria-hidden="true" i], [hidden], [inert]')) return;
    const box = element.getBoundingClientRect();
    element.focus({ preventScroll: box.bottom > 0 && box.top < window.innerHeight, ...options });
  };
  const returnToLink = () => {
    const followed = history.state?.relatexLink;
    const link = followed && pageLinks()[followed.index];
    if (link?.getAttribute('href') !== followed?.href) return;
    // A mouse follower sees no ring and no preview.
    focusKeepingScroll(link, followed?.mouse ? { focusVisible: false } : {});
    if (followed?.mouse) hide();
  };
  const reachDestination = () => {
    const target = location.hash && document.getElementById(fragmentID(location.hash));
    if (target?.hasAttribute('tabindex')) focusKeepingScroll(target, {});
    else if (target) {
      document.activeElement?.blur();
      focusDestination();
    }
  };
  const arrive = () => {
    const last = lastPlace();
    const at = history.state?.relatexAt;
    if (at === undefined) {
      // A new entry: a page or fragment just navigated to.
      history.replaceState({ ...history.state, relatexAt: last + 1 }, '');
      atPlace(last + 1);
      return;
    }
    atPlace(at);
    if (at === last) return; // a reload
    // After the browser has restored the scroll position.
    requestAnimationFrame(() => requestAnimationFrame(at < last ? returnToLink : reachDestination));
  };
  if (history.state?.relatexAt === undefined) arrive();
  window.addEventListener('popstate', arrive);
  window.addEventListener('pageshow', arrive);
  document.addEventListener('click', event => {
    const link = event.target.closest('a[href]');
    if (!link || event.defaultPrevented || event.button || event.ctrlKey || event.metaKey || event.shiftKey ||
        event.altKey || link.target || !fragmentID(link.getAttribute('href'))) return;
    const followed = { index: pageLinks().indexOf(link), href: link.getAttribute('href'), mouse: event.detail > 0 };
    history.replaceState({ ...history.state, relatexLink: followed }, '');
  });

  // A display formula or table wrapper wider than the page scrolls sideways. Only after layout is
  // it known which ones do: each that overflows becomes a named, focusable group, so the keyboard
  // can scroll it (WCAG 2.1.1, axe scrollable-region-focusable) without adding duplicate region
  // landmarks; one that fits gets no tab stop.
  // A linked equation keeps its original focus target when it fits again.
  const scrollable = new WeakMap();
  const scrollAttributes = ['tabindex', 'role', 'aria-label'];
  const scrollableLabel = (element) => {
    if (element.classList.contains('table-scroll')) {
      const table = element.querySelector(':scope > table');
      const id = table?.getAttribute('aria-labelledby')?.trim();
      const caption = id && !/\s/.test(id) && document.getElementById(id);
      const label = table?.getAttribute('aria-label')?.trim() ||
        (caption && caption.textContent.trim().replace(/\s+/g, ' '));
      return label ? `${label}, scrollable` : 'Table, scrollable';
    }
    // A referenced equation already carries its name.
    const named = element.getAttribute('aria-label');
    if (named) return `${named}, scrollable`;
    let number = element.querySelector(':scope > [data-kind="text"]')?.textContent.trim();
    if (!number) {
      // A nowrap span can join the printed tag to its formula, just as
      // it joins punctuation. Only use a single parenthesized identifier.
      const joined = element.querySelectorAll(':scope > [data-join] > [data-kind="text"]');
      const tag = joined.length === 1 && joined[0].textContent.trim();
      if (tag && /^\([A-Za-z0-9][A-Za-z0-9.:-]*\)$/.test(tag)) number = tag;
    }
    if (!number) {
      const labels = element.querySelectorAll('math mtd[intent=":equation-label"]');
      if (labels.length === 1) number = labels[0].textContent.trim();
    }
    return number ? `Equation ${number}, scrollable` : 'Display formula, scrollable';
  };
  // An inline formula is its own scroller (CSS), and focusable by tabindex alone: no role, no name.
  const inlineMath = 'main span[data-kind="math"]:not(.display_math *, .table-scroll *, a *, [aria-hidden="true" i] *, [hidden] *)';
  const markScrollable = () => {
    for (const element of document.querySelectorAll(`main .display_math, main .table-scroll, ${inlineMath}`)) {
      // overflow-x: auto makes the other axis scroll too: a tall formula overflows downwards.
      const inline = element.matches('span[data-kind="math"]');
      // Focus must not nest: a formula holding a focusable child is already reachable.
      const overflows = !element.closest('[aria-hidden="true" i], [hidden]') &&
        !(inline && element.querySelector('a, button, input, select, textarea, [tabindex]')) &&
        (element.scrollWidth > element.clientWidth || element.scrollHeight > element.clientHeight);
      if (overflows === scrollable.has(element)) continue;
      if (!overflows) {
        for (const [name, value] of scrollable.get(element)) {
          if (value === null) element.removeAttribute(name);
          else element.setAttribute(name, value);
        }
        scrollable.delete(element);
        continue;
      }
      scrollable.set(element, scrollAttributes.map(name => [name, element.getAttribute(name)]));
      element.setAttribute('tabindex', '0');
      if (inline) continue;
      // A named group inside a cell replaces the cell's text and citations in its
      // accessible name. Keep keyboard scrolling without overriding that name.
      if (element.matches('.table-scroll') && element.closest('td, th')) continue;
      element.setAttribute('role', 'group');
      element.setAttribute('aria-label', scrollableLabel(element));
    }
  };
  markScrollable();
  window.addEventListener('load', markScrollable);
  if (document.fonts) document.fonts.ready.then(markScrollable);
  // A formula grows when its fonts arrive, a display or table shrinks with the window: each change
  // of either size marks them again, after layout.
  if (typeof ResizeObserver === 'function') {
    const observer = new ResizeObserver(markScrollable);
    for (const element of document.querySelectorAll(`main .display_math, main .display_math math, main .table-scroll, main .table-scroll > table, ${inlineMath}`)) {
      observer.observe(element);
    }
  } else {
    window.addEventListener('resize', markScrollable);
  }
})();
