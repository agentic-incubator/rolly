// rolly's pattern reports: what the history and the marks say about everyone at once. The last
// section finds people by meaning, when a model on this computer has been set up for it.
//
// The counting and the searching are done by the program (internal/core/insights.go and
// meaning.go). This file asks, draws the table it gets back, and links each person to their card in
// the rolodex. Like the other screens it never builds HTML out of text: h() puts text in as text.
'use strict';
(() => {
  const $ = id => document.getElementById(id);

  // h makes an element. props: class, data {..}, on {event: fn}, and any attribute.
  function h(tag, props, ...kids) {
    const el = document.createElement(tag);
    for (const [k, v] of Object.entries(props || {})) {
      if (v === null || v === undefined || v === false) continue;
      if (k === 'class') el.className = v;
      else if (k === 'data') { for (const [dk, dv] of Object.entries(v)) if (dv !== null && dv !== undefined) el.dataset[dk] = dv; }
      else if (k === 'on') for (const [ev, fn] of Object.entries(v)) el.addEventListener(ev, fn);
      else el.setAttribute(k, v === true ? '' : v);
    }
    for (const kid of kids.flat(Infinity)) {
      if (kid === null || kid === undefined || kid === false || kid === '') continue;
      el.append(kid.nodeType ? kid : document.createTextNode(String(kid)));
    }
    return el;
  }
  const fill = (el, ...kids) => { el.replaceChildren(...kids.flat(Infinity).filter(k => k !== null && k !== undefined && k !== false && k !== '')); return el; };
  const num = n => Number(n || 0).toLocaleString();

  class SignedOut extends Error {}
  async function call(method, path, body) {
    const init = {method, headers: {}, credentials: 'same-origin', cache: 'no-store'};
    if (body !== undefined) { init.headers['Content-Type'] = 'application/json'; init.body = JSON.stringify(body); }
    let res;
    try { res = await fetch(path, init); }
    catch { throw new Error('rolly is not answering. Is it still running?'); }
    if (res.status === 401) { showGate(); throw new SignedOut('signed out'); }
    const isJSON = (res.headers.get('Content-Type') || '').startsWith('application/json');
    const data = isJSON ? await res.json().catch(() => null) : null;
    if (!res.ok) throw new Error((data && data.error) || 'That did not work. Try again.');
    return data;
  }
  const get = path => call('GET', path);

  let reports = [];     // the reports rolly has: {key, title, about}
  let key = '';         // the one being shown
  let shown = null;     // what rolly sent for it, with the rows read so far
  let asked = 0;        // counts requests, so a slow answer to an old one is dropped

  const MEANING = 'meaning';   // the section that is not a report
  let meaning = null;   // where meaning-based search stands: what rolly says, and the last answer
  let words = '';       // what was last typed into its box
  let busy = '';        // what it is doing right now, in words

  function showGate() { fill($('pane')); $('app').hidden = true; $('gate').hidden = false; }
  function flash(msg) { const f = $('flash'); f.textContent = msg || ''; f.hidden = !msg; f.classList.toggle('bad', !!msg); }

  function drawTabs() {
    fill($('tabs'), reports.map(r => h('button', {type: 'button', class: 'chip', data: {report: r.key}, 'aria-pressed': String(r.key === key)}, r.title)),
      h('button', {type: 'button', class: 'chip', data: {report: MEANING}, 'aria-pressed': String(key === MEANING)}, 'Find by meaning'));
  }

  // ---- finding people by meaning ----

  function drawMeaning() {
    const st = meaning && meaning.status, found = meaning && meaning.found;
    const kids = [
      h('h2', null, 'Find by meaning'),
      h('p', {class: 'sub'}, 'Describe who you are looking for in your own words, for example "people who do bookkeeping for property firms". rolly compares what is known about each person, using a model that runs on this computer. Nothing leaves it.')];
    if (!st) kids.push(h('p', {class: 'quiet'}, 'Checking…'));
    else {
      kids.push(h('p', {class: 'note'}, st.next));
      if (!st.on) kids.push(h('div', {class: 'formbtns'}, h('a', {class: 'btn', href: '/admin#settings'}, 'Open Settings')));
      else {
        kids.push(h('p', {class: 'quiet'}, `Using ${st.engine}. In the index: ${num(st.indexed)} of ${num(st.people)} people` +
          (st.thin ? `, and ${num(st.thin)} more have nothing to go on but a name.` : '.')));
        kids.push(h('div', {class: 'line wrapline'},
          h('input', {type: 'text', id: 'mq', class: 'grow', maxlength: '500', placeholder: 'Who are you looking for?', 'aria-label': 'Who are you looking for?', value: words, disabled: !st.ready || !!busy}),
          h('button', {type: 'button', class: 'primary', id: 'mfind', disabled: !st.ready || !!busy}, 'Find'),
          (st.waiting > 0 || !st.ready) && st.people > 0 ? h('button', {type: 'button', id: 'mindex', disabled: !!busy}, st.indexed ? 'Update the index' : 'Make the index') : null));
      }
    }
    if (busy) kids.push(h('p', {class: 'quiet', role: 'status'}, busy));
    if (found && !busy) {
      kids.push(h('h3', null, found.like_id ? `People most like ${found.like_name || found.like_id}` : `Closest in meaning to "${found.text}"`));
      kids.push(h('div', {class: 'tablewrap'}, h('table', {class: 'report'},
        h('thead', null, h('tr', null, ['Person', 'Role', 'Company', 'Score', ''].map(c => h('th', {scope: 'col'}, c)))),
        h('tbody', null, found.people.map(p => h('tr', null,
          h('td', null, h('a', {href: '/#person=' + encodeURIComponent(p.id), title: 'Open this person in the rolodex'}, p.name || p.id)),
          h('td', {class: (p.role || '').length > 32 ? 'long' : null}, p.role || ''),
          h('td', {class: (p.company || '').length > 32 ? 'long' : null}, p.company || ''),
          h('td', null, Number(p.score).toFixed(2)),
          h('td', null, h('button', {type: 'button', data: {like: p.id}}, 'More like this'))))))));
      kids.push(h('p', {class: 'quiet'}, found.about));
    }
    fill($('pane'), h('section', {class: 'panel'}, kids));
  }

  async function loadMeaning() {
    const mine = ++asked;
    try {
      const st = await get('/api/meaning');
      if (mine !== asked) return;
      meaning = {status: st, found: meaning && meaning.found}; draw();
    } catch (err) { if (mine === asked && !(err instanceof SignedOut)) flash(err.message); }
  }

  // work runs one request for the meaning section, saying what is happening while it does.
  async function work(what, fn) {
    if (busy) return;
    const q = $('mq'); if (q) words = q.value;
    busy = what; flash(''); draw();
    try { await fn(); }
    catch (err) { if (!(err instanceof SignedOut)) flash(err.message); }
    busy = ''; draw();
    const again = $('mq'); if (again && !again.disabled) again.focus();
  }
  const find = () => { const q = $('mq'); const text = q ? q.value.trim() : ''; if (!text) return; return work('Looking…', async () => { meaning.found = await call('POST', '/api/meaning/search', {text}); }); };
  const like = id => work('Looking…', async () => { meaning.found = await call('POST', '/api/meaning/search', {contact_id: id}); });
  const index = () => work('Making the index. This can take a minute or two the first time: the model reads what is known about each person. Keep this page open.', async () => {
    await call('POST', '/api/meaning/index', {});
    meaning.status = await get('/api/meaning');
  });

  function draw() {
    if (key === MEANING) { drawMeaning(); return; }
    if (!shown) { fill($('pane'), h('section', {class: 'panel'}, h('p', {class: 'quiet'}, 'Working it out…'))); return; }
    const r = shown;
    const rows = r.rows.map(row => h('tr', null, row.cells.map((cell, i) =>
      h('td', {class: cell.length > 32 ? 'long' : null},
        i === 0 && row.id ? h('a', {href: '/#person=' + encodeURIComponent(row.id), title: 'Open this person in the rolodex'}, cell) : cell))));
    const more = r.next_offset ? h('button', {type: 'button', id: 'more'}, 'Show more') : null;
    fill($('pane'), h('section', {class: 'panel'},
      h('h2', null, r.title),
      h('p', {class: 'sub'}, r.about),
      r.note ? h('p', {class: 'note'}, r.note) : null,
      r.rows.length ? h('div', {class: 'tablewrap'}, h('table', {class: 'report'},
        h('thead', null, h('tr', null, r.columns.map(c => h('th', {scope: 'col'}, c)))),
        h('tbody', null, rows))) : null,
      r.rows.length ? h('div', {class: 'reportfoot'},
        h('p', {class: 'quiet'}, `Showing ${num(r.rows.length)} of ${num(r.total)}. Worked out for ${r.today}.`), more) : null));
  }

  async function load(next) {
    key = next === MEANING || reports.some(r => r.key === next) ? next : (reports[0] ? reports[0].key : '');
    if (!key) return;
    if (location.hash !== '#' + key) history.replaceState(null, '', '#' + key);
    shown = null; flash(''); drawTabs(); draw();
    if (key === MEANING) { await loadMeaning(); return; }
    const mine = ++asked;
    try {
      const got = await get('/api/patterns/' + encodeURIComponent(key));
      if (mine !== asked) return;
      shown = got; draw();
    } catch (err) { if (mine === asked && !(err instanceof SignedOut)) { fill($('pane')); flash(err.message); } }
  }

  async function more() {
    if (!shown || !shown.next_offset) return;
    const mine = ++asked, was = shown;
    try {
      const got = await get('/api/patterns/' + encodeURIComponent(key) + '?offset=' + was.next_offset);
      if (mine !== asked) return;
      got.rows = was.rows.concat(got.rows);
      shown = got; draw();
    } catch (err) { if (mine === asked && !(err instanceof SignedOut)) flash(err.message); }
  }

  $('tabs').addEventListener('click', e => { const b = e.target.closest('[data-report]'); if (b) load(b.dataset.report); });
  $('pane').addEventListener('click', e => {
    if (e.target.closest('#more')) more();
    else if (e.target.closest('#mfind')) find();
    else if (e.target.closest('#mindex')) index();
    else { const b = e.target.closest('[data-like]'); if (b) like(b.dataset.like); }
  });
  $('pane').addEventListener('keydown', e => { if (e.key === 'Enter' && e.target.id === 'mq') { e.preventDefault(); find(); } });
  window.addEventListener('hashchange', () => { if (location.hash.slice(1) !== key) load(location.hash.slice(1)); });

  (async () => {
    try {
      reports = (await get('/api/patterns')).reports || [];
      $('gate').hidden = true; $('app').hidden = false;
      await load(location.hash.slice(1));
    } catch (err) { if (!(err instanceof SignedOut)) { $('app').hidden = false; flash(err.message); } }
  })();
})();
