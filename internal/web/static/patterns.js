// rolly's pattern reports: what the history and the marks say about everyone at once.
//
// The counting is done by the program (internal/core/insights.go). This file asks for one report,
// draws the table it gets back, and links each person to their card in the rolodex. Like the other
// screens it never builds HTML out of text: h() puts text in as text.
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
  async function get(path) {
    let res;
    try { res = await fetch(path, {credentials: 'same-origin', cache: 'no-store'}); }
    catch { throw new Error('rolly is not answering. Is it still running?'); }
    if (res.status === 401) { showGate(); throw new SignedOut('signed out'); }
    const isJSON = (res.headers.get('Content-Type') || '').startsWith('application/json');
    const data = isJSON ? await res.json().catch(() => null) : null;
    if (!res.ok) throw new Error((data && data.error) || 'That did not work. Try again.');
    return data;
  }

  let reports = [];     // the reports rolly has: {key, title, about}
  let key = '';         // the one being shown
  let shown = null;     // what rolly sent for it, with the rows read so far
  let asked = 0;        // counts requests, so a slow answer to an old one is dropped

  function showGate() { fill($('pane')); $('app').hidden = true; $('gate').hidden = false; }
  function flash(msg) { const f = $('flash'); f.textContent = msg || ''; f.hidden = !msg; f.classList.toggle('bad', !!msg); }

  function drawTabs() {
    fill($('tabs'), reports.map(r => h('button', {type: 'button', class: 'chip', data: {report: r.key}, 'aria-pressed': String(r.key === key)}, r.title)));
  }

  function draw() {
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
    key = reports.some(r => r.key === next) ? next : (reports[0] ? reports[0].key : '');
    if (!key) return;
    if (location.hash !== '#' + key) history.replaceState(null, '', '#' + key);
    shown = null; flash(''); drawTabs(); draw();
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
  $('pane').addEventListener('click', e => { if (e.target.closest('#more')) more(); });
  window.addEventListener('hashchange', () => { if (location.hash.slice(1) !== key) load(location.hash.slice(1)); });

  (async () => {
    try {
      reports = (await get('/api/patterns')).reports || [];
      $('gate').hidden = true; $('app').hidden = false;
      await load(location.hash.slice(1));
    } catch (err) { if (!(err instanceof SignedOut)) { $('app').hidden = false; flash(err.message); } }
  })();
})();
