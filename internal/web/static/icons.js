/* rolly's own icons, drawn for rolly: thin lines on a 24 by 24 grid, in the colour of the words
   beside them. No icon library and nobody's logo. A button gets the icon its first word calls for;
   an element with data-icon gets the one it names. The words stay, except in a tight row, where
   they become the button's spoken name. */
(() => {
  const P = {
    add: 'M12 5v14M5 12h14',
    edit: 'M4 20h4L19 9l-4-4L4 16zM13 7l4 4',
    copy: 'M11 9h7a2 2 0 0 1 2 2v7a2 2 0 0 1-2 2h-7a2 2 0 0 1-2-2v-7a2 2 0 0 1 2-2zM5 15V6a2 2 0 0 1 2-2h9',
    ok: 'M4 12.5l5 5L20 6.5',
    undo: 'M9 6l-5 5 5 5M4 11h10a6 6 0 0 1 6 6v1',
    remove: 'M5 7h14M9 7V4h6v3M7 7l1 13h8l1-13',
    hide: 'M3 12s3.5-6 9-6 9 6 9 6-3.5 6-9 6-9-6-9-6zM4 20L20 4',
    photo: 'M5 6h14a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2zM8.500 13a3.500 3.500 0 1 0 7 0 3.500 3.500 0 1 0-7 0M8 6l1.500-2h5L16 6',
    import: 'M12 4v11M8 11l4 4 4-4M4 17v3h16v-3',
    export: 'M12 15V4M8 8l4-4 4 4M4 17v3h16v-3',
    merge: 'M6 4v3c0 5 6 4 6 9v4M18 4v3c0 5-6 4-6 9',
    contact: 'M8 8a4 4 0 1 0 8 0 4 4 0 1 0-8 0M4 21c0-4.500 3.500-7 8-7s8 2.500 8 7',
    history: 'M3.500 12a8.500 8.500 0 1 0 17 0 8.500 8.500 0 1 0-17 0M12 7v5l3.500 2',
    outreach: 'M4 5h16v11H10l-5 4v-4H4z',
    about: 'M7 3h10a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2zM9 8h6M9 12h6M9 16h3',
    email: 'M5 5h14a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2zM4 7l8 6 8-6',
    phone: 'M9.500 2.500h5A2.500 2.500 0 0 1 17 5v14a2.500 2.500 0 0 1-2.500 2.500h-5A2.500 2.500 0 0 1 7 19V5a2.500 2.500 0 0 1 2.500-2.500zM11 18h2',
    // Hunter helped here: a box with the gap filled in.
    filled: 'M12 4H6a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-6M14 4h6v6h-6zM15.500 5.500h3v3h-3zM17 6.500v1',
  };
  const WORDS = [
    [/photo$/i, 'photo'], [/^(\+|add\b|make token)/i, 'add'], [/^edit/i, 'edit'], [/^copy/i, 'copy'],
    [/^(save|copied|i sent|i have copied|done|approve|use this)/i, 'ok'],
    [/^(undo|discard|restore|reset)/i, 'undo'], [/^(\u00d7|remove|delete|clear)/i, 'remove'],
    [/^(hide from|unhide)/i, 'hide'], [/^(import|choose a file)/i, 'import'],
    [/^export/i, 'export'], [/^(merge|compare and merge|unmerge)/i, 'merge'],
    [/^fill gaps/i, 'filled'], [/^contact$/i, 'contact'], [/^history/i, 'history'], [/^outreach$/i, 'outreach'], [/^details$/i, 'about'],
  ];
  // In these rows the same few actions repeat, so the icon stands alone.
  const TIGHT = '.lg-b button, .copyline button';

  function draw(name) {
    const NS = 'http://www.w3.org/2000/svg';
    const svg = document.createElementNS(NS, 'svg'), path = document.createElementNS(NS, 'path');
    svg.setAttribute('viewBox', '0 0 24 24');
    svg.setAttribute('class', 'ri');
    svg.setAttribute('aria-hidden', 'true');
    svg.setAttribute('focusable', 'false');
    path.setAttribute('d', P[name]);
    svg.append(path);
    return svg;
  }

  function decorate(el) {
    if (el.querySelector('svg')) return;
    if (el.dataset.icon) { el.prepend(draw(el.dataset.icon)); return; }
    const first = el.firstChild;
    if (!first || first.nodeType !== Node.TEXT_NODE) return;
    const words = first.textContent.trim();
    const found = WORDS.find(([re]) => re.test(words));
    if (!found) return;
    if (el.matches(TIGHT) && /^(edit|\u00d7|copy|copied)$/i.test(words)) {
      if (!el.hasAttribute('aria-label') || /^cop/i.test(words)) el.setAttribute('aria-label', words);
      el.title = el.getAttribute('aria-label');
      el.classList.add('only');
      el.replaceChildren(draw(found[1]));
      return;
    }
    el.classList.remove('only');
    first.textContent = first.textContent.replace(/^\s*[+\u00d7]\s*/, '');
    el.prepend(draw(found[1]));
  }

  const sweep = () => { for (const el of document.querySelectorAll('button, [data-icon]')) decorate(el); };
  new MutationObserver(sweep).observe(document.body, {childList: true, subtree: true});
  sweep();
})();
