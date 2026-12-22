/* Filling gaps with Hunter: what to look for, who, what it may cost, the run, and what came back.
   Nothing about anyone is sent until Start. */
(() => {
  const $ = id => document.getElementById(id);
  const box = $('fill');
  const WANT = [['role', 'Role'], ['emails', 'Email'], ['company', 'Company'], ['location', 'Location'], ['phones', 'Phone']];
  const STEPS = ['What', 'Who', 'Check', 'Run', 'Results'];
  const want = new Set(['role', 'emails', 'company']);
  let ask = null;       // what the rolodex said when the steps were opened
  let step = 1, who = 'list', view = '', preview = null, credits = null, state = null, problem = '', busy = false, timer = null;
  const hints = {company: '', domain: ''};
  let era = 0;          // moves at each wipe, so an answer that arrives afterwards is dropped

  // Signing out, or a session that has run out, takes every name out of this box too.
  function wipe() {
    era++; clearTimeout(timer);
    ask = null; state = null; preview = null; credits = null; problem = ''; busy = false; view = '';
    hints.company = ''; hints.domain = '';
    if (box.open) box.close();
    box.replaceChildren();
  }

  function h(tag, attrs, ...kids) {
    const el = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs || {})) {
      if (v === false || v === null || v === undefined) continue;
      if (k === 'on') for (const [e, f] of Object.entries(v)) el.addEventListener(e, f);
      else if (k === 'data') Object.assign(el.dataset, v);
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
    if (res.status === 401) { wipe(); changed(); }   // the rolodex then shows its sign-in form
    if (mine !== era || res.status === 401) return new Promise(() => {});
    if (!res.ok) throw new Error((data && data.error) || 'try again');
    return data;
  }
  const changed = () => document.dispatchEvent(new CustomEvent('rolly:changed'));
  const people = n => n + (n === 1 ? ' person' : ' people');
  const num = n => String(Math.round(n * 10) / 10);
  const fieldName = key => (WANT.find(w => w[0] === key) || [key, key])[1].toLowerCase();

  // Run something, showing what goes wrong inside the box.
  async function go(fn) {
    if (busy) return;
    busy = true; problem = ''; draw();
    try { await fn(); } catch (err) { problem = err.message; }
    busy = false; draw();
  }

  const request = () => ({
    want: [...want], ...hints,
    who: ask.one ? {id: ask.one.id} : who === 'list' ? ask.list : who === 'view' ? {view} : {},
  });

  async function check() {
    preview = await api('POST', '/api/enrich/preview', request());
    step = 3;
    // The credits left. Hunter does not charge for this, and it names nobody.
    credits = await api('POST', '/api/admin/hunter/test', {key: ''}).catch(() => null);
  }

  function took(answer) {
    state = answer;
    const run = state.run;
    step = run && run.working ? 4 : 5;
    clearTimeout(timer);
    if (run && run.working && box.open) timer = setTimeout(watch, 700);
  }
  async function watch() {
    try { took(await api('GET', '/api/enrich')); } catch (err) { problem = err.message; }
    if (step === 5) changed();
    draw();
  }

  const button = (text, on, cls) => h('button', {type: 'button', class: cls, disabled: busy, on: {click: on}}, text);
  const bar = (...kids) => h('div', {class: 'formbtns'}, ...kids);
  const radio = (value, text) => h('label', {class: 'ck'}, h('input', {type: 'radio', name: 'fillWho', checked: who === value, on: {change: () => { who = value; draw(); }}}), h('span', null, text));

  const PANES = {
    1: () => [
      h('p', null, 'Hunter only fills what is empty. It never replaces what you already have.'),
      h('fieldset', null, h('legend', null, 'What should it look for?'),
        WANT.map(([key, text]) => h('label', {class: 'ck'}, h('input', {type: 'checkbox', checked: want.has(key), on: {change: e => { e.target.checked ? want.add(key) : want.delete(key); draw(); }}}), h('span', null, text)))),
      bar(h('button', {type: 'button', class: 'primary', disabled: !want.size || busy, on: {click: () => ask.one ? go(check) : (step = 2, draw())}}, 'Next'), button('Cancel', close)),
    ],
    2: () => [
      h('fieldset', null, h('legend', null, 'Who?'),
        radio('list', 'The list as filtered now (' + people(ask.count) + ')'),
        radio('view', 'A saved view'),
        who === 'view' && h('select', {'aria-label': 'Saved view', value: view, on: {change: e => { view = e.target.value; }}},
          ask.views.map(v => h('option', {value: v.key, selected: v.key === view}, v.label))),
        radio('all', 'Everyone with gaps')),
      h('p', {class: 'note'}, 'To narrow the list, close this and use search or the filters above it.'),
      bar(button('Next', () => go(check), 'primary'), button('Back', () => { step = 1; draw(); })),
    ],
    3: () => {
      const p = preview, left = credits && credits.account ? credits.account.remaining : null;
      const n = Math.min(p.ready, p.fits);
      return [
        h('dl', {class: 'sums'},
          h('dt', null, 'Chosen'), h('dd', null, people(p.chosen)),
          h('dt', null, 'Can be looked up'), h('dd', null, String(p.ready)),
          h('dt', null, 'Most it could use'), h('dd', null, num(p.most) + ' credits' + (left === null ? '' : ', and you have ' + num(left) + ' left'))),
        p.skipped.length > 0 && h('div', null, h('p', null, 'Left out:'), h('ul', null, p.skipped.map(s => h('li', null, s.count + ': ' + s.why)))),
        p.fits < p.ready && h('p', {class: 'note'}, 'One run may use ' + num(p.limit) + ' credits, so about ' + people(p.fits) + ' go first. You can carry on after.'),
        p.needs_match && h('div', null, h('p', null, 'There is nothing to match on. A company name or web address helps.'),
          [['company', 'Company'], ['domain', 'Web address, such as example.com']].map(([k, text]) => h('label', {class: 'lab'}, text,
            h('input', {type: 'text', value: hints[k], on: {input: e => { hints[k] = e.target.value; }}}))),
          bar(button('Check again', () => go(check)))),
        h('p', {class: 'note'}, 'Sent to Hunter for each person: their email or LinkedIn link, or their name and company. Never your notes or history. A copy of your rolodex is saved first. Nothing is sent yet.'),
        bar(n > 0 && h('button', {type: 'button', class: 'primary', disabled: busy, on: {click: () => go(async () => took(await api('POST', '/api/enrich/runs', request())))}}, 'Start'),
          button('Back', () => { step = ask.one ? 1 : 2; draw(); })),
      ];
    },
    4: () => {
      const run = state.run, done = run.lines.filter(l => l.state !== 'waiting').length;
      return [
        h('p', {role: 'status'}, 'Looked up ' + done + ' of ' + run.lines.length + '.'),
        h('progress', {max: run.lines.length, value: done, 'aria-label': 'Progress'}),
        h('p', {class: 'note'}, 'You can close this. It carries on, and the answers are saved one by one.'),
        bar(button('Stop', () => go(async () => { took(await api('POST', `/api/enrich/runs/${run.id}/stop`)); changed(); }))),
      ];
    },
    5: () => {
      const run = state.run;
      if (!run) return [h('p', null, 'There is nothing to show.'), bar(button('Close', close))];
      const count = s => run.lines.filter(l => l.state === s).length;
      const found = run.lines.filter(l => l.state === 'found'), other = run.lines.filter(l => l.state !== 'found' && l.detail);
      const left = count('waiting') + count('failed');
      const after = async (id, method, path, body) => { await api(method, path, body); took(await api('GET', '/api/enrich')); changed(); };
      return [
        h('p', {role: 'status'}, `Found something for ${people(count('found'))}, nothing for ${count('nothing') + count('blocked')}, failed for ${count('failed')}. Credits counted: ${num(run.spent)}.`),
        run.state === 'paused' && h('p', {class: 'aside bad'}, 'Stopped. ' + (run.note || '') + ' ' + people(left) + ' left.'),
        h('ul', {class: 'results'}, found.map(l => {
          const x = l.hunter;
          return h('li', null, h('div', {class: 'copyline'}, h('b', null, l.name),
              x && button('Remove', () => go(() => after(l.id, 'DELETE', '/api/people/' + encodeURIComponent(l.id) + '/hunter')), 'danger')),
            !x ? h('div', {class: 'note'}, 'Removed.') : [
              h('div', {class: 'note'}, x.name ? 'Hunter\u2019s name for them: ' + x.name : 'Hunter gave no name, so check this is the right person.'),
              x.filled.length > 0 && h('div', null, 'Filled: ' + x.filled.map(fieldName).join(', ') + '.'),
              x.says.map(s => h('div', {class: 'copyline'}, h('span', null, fieldName(s.field) + ': ' + s.value),
                button('Use this', () => go(() => after(l.id, 'POST', '/api/people/' + encodeURIComponent(l.id) + '/hunter/accept', s))))),
            ]);
        })),
        other.length > 0 && h('details', {open: found.length === 0}, h('summary', null, 'Why nothing was found'),
          h('ul', null, other.map(l => h('li', null, l.name + ': ' + l.detail)))),
        bar(
          left > 0 && button(count('waiting') ? 'Carry on' : 'Try these again', () => go(async () => took(await api('POST', `/api/enrich/runs/${run.id}/resume`))), 'primary'),
          found.length > 0 && button('Undo this run', () => {
            if (!confirm('Take back everything this run filled?')) return;
            go(async () => { const r = await api('POST', `/api/enrich/runs/${run.id}/undo`); changed(); state = {ready: true, run: null}; problem = 'Taken back for ' + people(r.undone) + '.' + (r.kept ? ' ' + r.kept + ' kept because they had changed since.' : ''); });
          }),
          button('Done', () => go(async () => { await api('POST', `/api/enrich/runs/${run.id}/close`); close(); })),
          button('Close', close)),
      ];
    },
    off: () => [h('p', null, 'Hunter is not set up yet. It needs your free or paid Hunter key.'),
      bar(h('a', {href: '/admin#hunter'}, 'Set up Hunter'), button('Close', close))],
  };

  function draw() {
    if (!box.open || !ask) return;
    box.replaceChildren(
      h('h2', {id: 'fillTitle'}, ask.one ? 'Fill gaps for ' + ask.one.name : 'Fill gaps'),
      step !== 'off' && h('ol', {class: 'steps'}, STEPS.map((s, i) => ask.one && i === 1 ? null : h('li', {'aria-current': step === i + 1 ? 'step' : false}, s))),
      ...PANES[step]().flat(Infinity).filter(Boolean),
      h('p', {class: 'warn', 'aria-live': 'polite'}, problem));
  }

  function close() { clearTimeout(timer); box.close(); }
  box.addEventListener('close', () => { clearTimeout(timer); if (ask) changed(); box.replaceChildren(); });
  document.addEventListener('rolly:wipe', wipe);

  document.addEventListener('rolly:fill', async e => {
    ask = e.detail; step = 1; preview = null; problem = ''; busy = false; hints.company = ''; hints.domain = '';
    view = view || (ask.views[0] || {}).key || '';
    box.showModal();
    box.replaceChildren(h('p', null, 'Looking\u2026'));
    try {
      state = await api('GET', '/api/enrich');
      // A run that is working, or waiting to be carried on, comes first.
      if (!state.ready) step = 'off';
      else if (state.run && (state.run.working || state.run.state === 'paused')) took(state);
    } catch (err) { problem = err.message; }
    draw();
  });
})();
