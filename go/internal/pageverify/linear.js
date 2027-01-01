(math => {
  // A formula of the page in one line of text, for a finding to name it by: a part of more than one sign that is
  // divided or set as a script stands in brackets, and a space follows a fraction, so that 1/N v is not 1/(N v).
  const signs = text => [...new Intl.Segmenter('en', {granularity: 'grapheme'}).segment(text)].length;
  const part = element => {
    const text = linear(element).trim();
    return signs(text) > 1 ? `(${text})` : text;
  };
  const all = element => [...element.children].map(linear).join('');
  const FORMS = {
    mfrac: ([over, under]) => `${part(over)}/${part(under)} `,
    msub: ([base, sub]) => `${linear(base)}_${part(sub)}`,
    msup: ([base, sup]) => `${linear(base)}^${part(sup)}`,
    msubsup: ([base, sub, sup]) => `${linear(base)}_${part(sub)}^${part(sup)}`,
    munder: ([base, under]) => `${linear(base)}_${part(under)}`,
    mover: ([base, over]) => `${linear(base)}^${part(over)}`,
    munderover: ([base, under, over]) => `${linear(base)}_${part(under)}^${part(over)}`,
    msqrt: (children, element) => `√(${all(element)})`,
    mroot: ([base, index]) => `${part(index)}√(${linear(base)})`,
    mtr: children => `${children.map(linear).join(' ')}; `,
    semantics: ([first]) => linear(first),
  };
  const linear = element => {
    if (!element || /^annotation/.test(element.localName)) return '';
    if (/^(mi|mn|mo|mtext|ms)$/.test(element.localName)) return element.textContent.replace(/[\u2061-\u2064\u200b]/g, '');
    const form = FORMS[element.localName];
    return form ? form([...element.children], element) : all(element);
  };
  return [...linear(math).replace(/\s+/g, ' ').trim().replace(/;$/, '')].slice(0, 60).join('');
})
