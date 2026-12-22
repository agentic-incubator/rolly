/* Finding colleagues with Hunter: where they work, which roles, what it may cost, then who to keep.
   Only the company's web address and the filters are sent, and only on Count and Search. */
(() => {
  const $ = id => document.getElementById(id);
  const box = $('colleagues');
  const NAMES = {it: 'IT', hr: 'HR'};
  let ask = null, at = null;   // the person the steps were opened from, and where they work
  let step = 1, form = null, counts = null, credits = null, found = null, picked = new Set(), added = 0, note = '', problem = '', busy = false;
  let era = 0;                 // moves at each wipe, so an answer that arrives afterwards is dropped

  // Signing out, or a session that has run out, takes every name out of this box.
  function wipe() {
    era++;
    ask = at = form = counts = credits = found = null; picked = new Set(); problem = note = ''; busy = false;
    if (box.open) box.close();
    box.replaceChildren();
  }

  function h(tag, attrs, ...kids) {
    const el = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs || {})) {
      if (v === false || v === null || v === undefined) continue;
      if (k === 'on') for (const [e, f] of Object.entries(v)) el.addEventListener(e, f);
      else if (k === 'class') el.className = v;
      else if (k === 'checked') el.checked = v;
      else if (k === 'value') el.value = v;
      else el.setAttribute(k, v === true ? '' : v);
    }
    el.append(...kids.flat(Infinity).filter(k => k !== null && k !== undefined && k !== false && k !== ''));
    return el;
  }

  async function api(method, path, body) {
    const init = {method, credentials: 'same-origin', cache: 'no-store', headers: {}};
    if (body !== undefined) { init.headers['Content-Type'] = 'application/json'; init.body = JSON.stringify(body); }
    const mine = era;
    let res;
    try { res = await fetch(path, init); }
    catch { throw new Error('rolly is not answering. Is it still running?'); }
    const data = await res.json().catch(() => null);
    if (res.status === 401) { wipe(); changed(); }
    if (mine !== era || res.status === 401) return new Promise(() => {});
    if (!res.ok) throw new Error((data && data.error) || 'try again');
    return data;
  }
  const changed = () => document.dispatchEvent(new CustomEvent('rolly:changed'));
  const people = n => n + (n === 1 ? ' person' : ' people');
  const word = k => NAMES[k] || k.charAt(0).toUpperCase() + k.slice(1);

  async function go(fn) {
    if (busy) return;
    busy = true; problem = ''; draw();
    try { await fn(); } catch (err) { problem = err.message; }
    busy = false; draw();
  }

  const button = (text, on, cls) => h('button', {type: 'button', class: cls, disabled: busy, on: {click: on}}, text);
  const bar = (...kids) => h('div', {class: 'formbtns'}, ...kids);
  const tick = (checked, text, on, extra) => h('label', {class: 'ck'}, h('input', {type: 'checkbox', checked, disabled: extra, on: {change: on}}), h('span', null, text));
  const flip = (set, key, on) => { on ? set.add(key) : set.delete(key); };
  const field = (label, key, attrs) => h('label', {class: 'lab'}, label, h('input', {type: 'text', value: form[key], ...attrs, on: {input: e => { form[key] = e.target.value; }}}));
  const close = () => box.close();

  const PANES = {
    1: () => [
      h('p', null, 'Hunter looks for other people at the same company. You choose who to keep; nobody is added by itself.'),
      field('Company web address', 'domain', {placeholder: 'example.com', autocomplete: 'off'}),
      !at.domain && h('p', {class: 'note'}, 'There is no company email on this card, so type the address of their website.'),
      h('div', null, button('See how many there are (free)', () => go(async () => { counts = await api('POST', '/api/colleagues/count', {domain: form.domain}); }))),
      counts && h('p', {class: 'note'}, counts.total ? 'Hunter knows ' + people(counts.total) + ' there.' : 'Hunter knows nobody there.'),
      h('fieldset', null, h('legend', null, 'Departments (none ticked means any)'), h('div', {class: 'picks'},
        at.departments.map(d => tick(form.departments.has(d), word(d) + (counts && counts.departments && counts.departments[d] ? ' (' + counts.departments[d] + ')' : ''), e => flip(form.departments, d, e.target.checked))))),
      h('fieldset', null, h('legend', null, 'Seniority (none ticked means any)'), h('div', {class: 'picks'},
        at.seniorities.map(s => tick(form.seniority.has(s), word(s), e => flip(form.seniority, s, e.target.checked))))),
      field('Job titles (optional, with commas between)', 'titles', {placeholder: 'Head of partnerships, VP sales'}),
      field('Show me at most (up to ' + at.most + ')', 'limit', {inputmode: 'numeric'}),
      bar(button('Next', () => go(async () => {
        if (!form.domain.trim()) throw new Error('type the company’s web address, such as example.com');
        const n = Math.round(Number(form.limit));
        form.limit = String(n >= 1 ? Math.min(n, at.most) : at.start);
        step = 2;
        credits = await api('POST', '/api/admin/hunter/test', {key: ''}).catch(() => null);
      }), 'primary'), button('Cancel', close)),
    ],
    2: () => {
      const left = credits && credits.ok && credits.account ? credits.account.left : null;
      return [
        h('dl', {class: 'kv'},
          h('dt', null, 'Company'), h('dd', null, form.domain.trim()),
          h('dt', null, 'People'), h('dd', null, 'at most ' + form.limit),
          h('dt', null, 'Most it could use'), h('dd', null, form.limit + ' credits' + (left === null ? '' : ', and you have ' + Math.round(left * 10) / 10 + ' left'))),
        h('p', {class: 'note'}, 'Sent to Hunter: the company’s web address and your choices above. No names, no notes. Nothing is sent yet.'),
        bar(button('Search', () => go(async () => {
          found = await api('POST', '/api/colleagues/search', {domain: form.domain, departments: [...form.departments], seniority: [...form.seniority], titles: form.titles, limit: Number(form.limit)});
          picked = new Set(); added = 0; note = ''; step = 3;
        }), 'primary'), button('Back', () => { step = 1; draw(); })),
      ];
    },
    3: () => {
      const left = found.people.filter(p => p.have_id !== 'added');   // the ones just added leave the list
      const fresh = left.filter(p => !p.have_id);
      return [
        h('p', null, found.people.length ? 'Tick who to add. These people never gave you their details, so keep only those you have a reason to.' : 'Hunter found nobody for those choices. Try fewer departments or titles.'),
        found.people.length > 0 && h('p', {class: 'note'}, 'Found ' + found.people.length + (added ? ', added ' + added : '') + ', ' + fresh.length + ' left to choose.'),
        left.map(p => h('div', {class: 'found'},
          tick(picked.has(p.n), p.name, e => { flip(picked, p.n, e.target.checked); draw(); }, !!p.have_id),
          h('div', {class: 'note'}, [p.role, p.email, p.score ? 'score ' + p.score : '', p.guess ? 'the email is a guess' : '', p.have_id ? 'already in your rolodex' : ''].filter(Boolean).join(' · ')))),
        note && h('p', {role: 'status'}, note),
        bar(fresh.length > 0 && button(picked.size ? 'Add ' + people(picked.size) : 'Add ticked people', () => go(async () => {
          const out = await api('POST', '/api/colleagues/add', {search: found.search, picked: [...picked]});
          for (const p of found.people) if (picked.has(p.n)) p.have_id = 'added';
          added += out.added; picked = new Set(); note = 'Added ' + people(out.added) + '.';
          changed();
        }), 'primary'),
        added > 0 && button('Undo adding', () => go(async () => {
          const out = await api('POST', '/api/colleagues/undo', {search: found.search});
          added = 0; changed();
          note = out.kept ? 'Undone, except what you have changed since.' : 'Undone.';
          found.people = []; step = 4;
        })), button('Done', close)),
      ];
    },
    4: () => [h('p', {role: 'status'}, note), bar(button('Search again', () => { step = 1; draw(); }), button('Done', close))],
    off: () => [
      h('p', null, 'Hunter is off. Set it up first; it takes a minute.'),
      bar(h('a', {href: '/admin#hunter'}, 'Set up Hunter'), button('Cancel', close)),
    ],
  };

  function draw() {
    if (!box.open || !ask) return;
    const held = box.scrollTop;
    // A pane holds lists and left-out parts; replaceChildren would print them as words.
    box.replaceChildren(...[
      h('h2', {id: 'colTitle'}, 'Find colleagues of ' + ask.name),
      at && at.company && h('p', {class: 'note'}, at.company),
      at ? PANES[at.ready ? step : 'off']() : [h('p', null, 'One moment…'), bar(button('Cancel', close))],
      h('p', {class: 'warn', role: 'alert'}, problem),
    ].flat(Infinity).filter(Boolean));
    box.scrollTop = held;
  }

  document.addEventListener('rolly:colleagues', e => {
    ask = e.detail; at = found = counts = credits = null; step = 1; problem = note = ''; busy = false;
    box.replaceChildren(); box.showModal();
    go(async () => {
      at = await api('GET', '/api/colleagues/' + encodeURIComponent(ask.id));
      form = {domain: at.domain, departments: new Set(), seniority: new Set(), titles: '', limit: String(at.start)};
    });
  });
  box.addEventListener('close', () => box.replaceChildren());
  document.addEventListener('rolly:wipe', wipe);
})();
