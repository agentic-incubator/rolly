// rolly's screens. Plain JavaScript, no libraries, nothing fetched from the internet.
//
// The page never builds HTML out of text: every piece of the screen is made with h() below, which
// puts text in as text. A contact's name, note or headline can therefore never turn into markup.
// The rules themselves (who matches a filter, the order of the list, who is ready for an invite)
// live in the program, not here: this file asks for an answer and draws it.
'use strict';
(() => {
  const $ = id => document.getElementById(id);
  const num = n => Number(n || 0).toLocaleString();
  const many = (n, one, more) => n === 1 ? one : more;

  // h makes an element. props: class, data {..}, value, and any attribute. kids: text or elements.
  function h(tag, props, ...kids) {
    const el = document.createElement(tag);
    let value;
    for (const [k, v] of Object.entries(props || {})) {
      if (v === null || v === undefined || v === false) continue;
      if (k === 'class') el.className = v;
      else if (k === 'data') for (const [dk, dv] of Object.entries(v)) el.dataset[dk] = dv;
      else if (k === 'value') value = v;
      else el.setAttribute(k, v === true ? '' : v);
    }
    for (const kid of kids.flat(Infinity)) {
      if (kid === null || kid === undefined || kid === false || kid === '') continue;
      el.append(kid.nodeType ? kid : document.createTextNode(String(kid)));
    }
    if (value !== undefined) el.value = value;
    return el;
  }
  const fill = (el, ...kids) => { el.replaceChildren(...kids.flat(Infinity).filter(k => k !== null && k !== undefined && k !== false && k !== '')); return el; };

  // ---- talking to rolly ----

  class SignedOut extends Error {}
  async function api(method, path, body, headers) {
    const init = {method, headers: {...(headers || {})}, credentials: 'same-origin', cache: 'no-store'};
    if (body instanceof Blob) init.body = body;
    else if (body !== undefined) { init.headers['Content-Type'] = 'application/json'; init.body = JSON.stringify(body); }
    let res;
    try { res = await fetch(path, init); }
    catch { throw new Error('rolly is not answering. Is it still running?'); }
    if (res.status === 401 && path !== '/api/signin') { showGate(''); throw new SignedOut('signed out'); }
    const isJSON = (res.headers.get('Content-Type') || '').startsWith('application/json');
    if (!res.ok) { const data = isJSON ? await res.json().catch(() => null) : null; throw new Error((data && data.error) || 'try again'); }
    return isJSON ? res.json() : res;
  }
  const say = err => (err && err.message) || 'try again';

  // ---- state ----

  const st = {q: '', sources: new Set(), view: '', details: '', hideStaff: true, sort: 'last', reverse: false};
  let boot = null;            // lists, fields, views and settings
  let pageSize = 200;
  let shown = 200;            // how many rows the list may show
  let list = {rows: [], total: 0, stats: null};
  let sel = null;             // the open person's id
  let card = null;            // the open person's card, as rolly sent it
  let cardJSON = '';
  let drawnShape = '';        // the set-up the open card was drawn with
  let revision = 0;           // moves whenever anything in the rolodex changes
  let mergeMode = false;
  const mergeSel = [];        // the {id, name} ticked to merge, in the order ticked
  let pickMode = false;
  const picked = new Map();     // id -> name, the people ticked for filling gaps
  let comparing = false;      // the compare-and-merge screen is open in the card
  let lastFk = '';
  let lastRemoved = null;     // the history entry just removed, for Undo
  let lastHunter = null;      // the Hunter data just removed, for Undo
  let cardTab = 'contact';    // the part of the card being shown; it stays as you move between people
  let noteTimer = null;
  let notePending = null;

  // ---- reading the metadata ----

  const vocab = key => (boot.meta.vocabs[key] || {options: []}).options || [];
  const choices = key => vocab(key).filter(o => o.active).sort((a, b) => a.rank - b.rank);
  const flag = (o, f) => !!(o && o.meaning && o.meaning[f]);
  const label = (key, k) => { const o = vocab(key).find(o => o.key === k); return o ? o.label : (k || ''); };
  const fallback = key => (choices(key).find(o => flag(o, 'default')) || {key: ''}).key;
  const fieldLabel = key => (boot.meta.fields.find(f => f.key === key) || {label: key}).label;
  const setting = key => boot.meta.settings[key] || '';
  // A set value whose choice has since been switched off still has to show.
  const withCurrent = (key, current) => { const list = choices(key); const o = vocab(key).find(o => o.key === current); return current && o && !list.includes(o) ? [...list, o] : list; };
  const today = () => { const d = new Date(); return new Date(d - d.getTimezoneOffset() * 60000).toISOString().slice(0, 10); };
  const SORTS = {last: 'Last name', first: 'First name', role: 'Role', company: 'Company', source: 'Source', recent: 'Last interaction', closeness: 'Closeness', connected: 'LinkedIn connected date'};
  const EMPTY_CARD = 'Pick a person to see how you know them and to mark where you\u2019ve talked.';

  // ---- signing in ----

  // Signing out, or a session that has run out, takes every person off the page, so nothing is
  // left sitting behind the sign-in form.
  function wipe() {
    clearTimeout(noteTimer); notePending = null; boot = null; listSeq++;   // answers still on their way are dropped
    list = {rows: [], total: 0, stats: null}; sel = null; card = null; cardJSON = '';
    mergeSel.length = 0; picked.clear(); setPick(false); comparing = false; lastRemoved = null; st.q = ''; $('q').value = '';
    document.dispatchEvent(new Event('rolly:wipe'));   // the fill-gaps box lives outside #app
    fill($('rows')); fill($('card')); fill($('stats')); fill($('mergeInfo'));
  }
  // A late answer that finds the session gone calls this again with no message; what the form
  // already says is kept.
  function showGate(msg) {
    const fresh = $('gate').hidden;
    wipe(); $('app').hidden = true; $('gate').hidden = false;
    if (msg || fresh) $('gateState').textContent = msg || '';
    if (fresh) $('gateCode').focus();
  }
  async function signIn(code) { await api('POST', '/api/signin', {code}); }
  $('gateForm').addEventListener('submit', async e => {
    e.preventDefault();
    try { await signIn($('gateCode').value.trim()); $('gateCode').value = ''; $('gate').hidden = true; await start(); }
    catch (err) { $('gateState').textContent = say(err); }
  });
  $('signOut').addEventListener('click', async () => { try { await flushNote(); await api('POST', '/api/signout', {}); } catch { /* already out */ } showGate('You are signed out. To come back, open the link rolly printed when it started.'); });

  // ---- the header and the filter bar ----

  function drawChrome() {
    const title = setting('title') || 'rolly';
    document.title = title;
    $('title').textContent = title;
    $('hunterNote').hidden = setting('hunter_on') !== '1';
    $('description').textContent = setting('description') || 'The people you know, in one list. Everything here stays on this computer.';
    const core = choices('source').filter(o => flag(o, 'core'));
    for (const k of [...st.sources]) if (!core.some(o => o.key === k)) st.sources.delete(k);
    fill($('sourceChips'), core.map(o => [h('button', {type: 'button', class: 'chip', data: {source: o.key}, 'aria-pressed': String(st.sources.has(o.key))}, o.short_label || o.label), ' ']));
    const views = boot.meta.views.filter(v => v.active !== false).sort((a, b) => a.rank - b.rank);
    if (!views.some(v => v.key === st.view)) st.view = views.length ? views[0].key : '';
    fill($('view'), views.map(v => h('option', {value: v.key}, v.label))); $('view').value = st.view;
    const sorts = boot.sorts || Object.keys(SORTS);
    if (!sorts.includes(st.sort)) st.sort = sorts[0];
    fill($('sortBy'), sorts.map(s => h('option', {value: s}, 'Sort: ' + (SORTS[s] || s)))); $('sortBy').value = st.sort;
    $('more').textContent = `Show ${num(pageSize)} more`;
    const li = boot.linkedin || {total: 0};
    $('liState').textContent = li.total
      ? `LinkedIn: ${num(li.total)} connections loaded, ${num(li.matched)} matched to people already here, ${num(li.alone)} new.`
      : 'LinkedIn: nothing imported yet. Use \u201cImport LinkedIn connections\u201d and pick Connections.csv from your LinkedIn data download.';
  }
  const job = text => { $('jobState').hidden = !text; $('jobState').textContent = text || ''; };

  function changed() { shown = pageSize; refreshList(); }
  $('sourceChips').addEventListener('click', e => { const b = e.target.closest('[data-source]'); if (!b) return; const k = b.dataset.source; st.sources.has(k) ? st.sources.delete(k) : st.sources.add(k); b.setAttribute('aria-pressed', String(st.sources.has(k))); changed(); });
  let qTimer;
  $('q').addEventListener('input', e => { st.q = e.target.value.trim(); clearTimeout(qTimer); qTimer = setTimeout(changed, 120); });
  $('view').addEventListener('change', e => { st.view = e.target.value; changed(); });
  $('details').addEventListener('change', e => { st.details = e.target.value; changed(); });
  $('hideStaff').addEventListener('click', e => { st.hideStaff = !st.hideStaff; e.currentTarget.setAttribute('aria-pressed', String(st.hideStaff)); refreshList(); });
  $('more').addEventListener('click', () => { shown += pageSize; refreshList(); });
  $('sortBy').addEventListener('change', e => { st.sort = e.target.value; changed(); });
  $('sortDir').addEventListener('click', e => { st.reverse = !st.reverse; e.currentTarget.textContent = st.reverse ? 'Z\u2192A' : 'A\u2192Z'; changed(); });

  // ---- the list ----

  function avatar(row, size) {
    if (row.photo && row.photo.file) return h('img', {class: 'av av' + size, src: '/photos/' + encodeURIComponent(row.photo.file), alt: '', width: size, height: size, loading: 'lazy'});
    const el = h('span', {class: 'av ini av' + size}, row.initials || '?');
    el.style.background = `hsl(${Number(row.hue) || 0} 35% 42%)`;
    return el;
  }
  const TAG = {source: 'tag', closeness: 'tag cl', channel: 'tag ch', hunter: 'tag hu'};

  let listSeq = 0;
  async function refreshList() {
    const seq = ++listSeq;
    const q = new URLSearchParams();
    if (st.q) q.set('q', st.q);
    for (const s of st.sources) q.append('source', s);
    if (st.view) q.set('view', st.view);
    if (st.details) q.set('details', st.details);
    if (!st.hideStaff) q.set('staff', '1');
    q.set('sort', st.sort);
    if (st.reverse) q.set('reverse', '1');
    const fk = q.toString();
    const got = {rows: [], total: 0, stats: null};
    try {
      while (got.rows.length < shown) {
        q.set('offset', got.rows.length); q.set('limit', Math.min(200, shown - got.rows.length));
        const res = await api('GET', '/api/people?' + q);
        if (seq !== listSeq) return;
        got.total = res.total; got.stats = res.stats;
        const rows = res.rows || [];
        got.rows.push(...rows);
        if (!rows.length || got.rows.length >= got.total) break;
      }
    } catch (err) { if (!(err instanceof SignedOut)) $('dbState').textContent = 'Couldn\u2019t load the list: ' + say(err); return; }
    list = got; drawList(fk);
  }

  function drawList(fk) {
    const s = list.stats || {};
    fill($('stats'), [[num(s.selected), 'selected'], [num(s.people), 'people'], [num(s.with_email), 'with email'], [num(s.multi_core), 'in 2+ core sources'], [num(s.known), 'known to you']]
      .map(([b, t]) => h('div', {class: 'stat'}, h('b', null, b), h('span', null, t))));
    $('count').textContent = `${num(list.total)} ${many(list.total, 'match', 'matches')}`;
    $('dbState').textContent = `${num(s.with_marks)} with your marks or notes`;
    const box = $('rows');
    let keepTop = box.scrollTop;
    if (fk !== undefined && fk !== lastFk) { keepTop = 0; lastFk = fk; }
    fill(box, list.rows.length ? list.rows.map(r => h('div', {class: `row dot-${r.dot}${sel === r.id ? ' sel' : ''}`, tabindex: '0', data: {id: r.id}},
      h('span', {class: 'dot', 'aria-hidden': 'true'}), avatar(r, 36),
      h('div', {class: 'fill'},
        h('div', {class: 'nm'}, mergeMode ? h('input', {type: 'checkbox', class: 'mck', data: {mid: r.id, name: r.name}, checked: mergeSel.some(x => x.id === r.id), 'aria-label': 'Select to merge'}) : null, pickMode ? h('input', {type: 'checkbox', class: 'mck', data: {pid: r.id, name: r.name}, checked: picked.has(r.id), 'aria-label': 'Fill gaps for ' + r.name}) : null, r.name),
        h('div', {class: 'meta'}, r.detail)),
      h('div', {class: 'tags'}, (r.tags || []).map(t => h('span', {class: TAG[t.kind] || 'tag', data: t.kind === 'hunter' ? {icon: 'filled'} : {}}, t.label)))))
      : h('div', {class: 'empty'}, 'No one matches these filters.'));
    box.scrollTop = keepTop;
    $('moreWrap').hidden = list.total <= list.rows.length;
    pickBar();
  }
  const markSelected = () => { for (const r of $('rows').querySelectorAll('.row')) r.classList.toggle('sel', r.dataset.id === sel); };

  $('rows').addEventListener('click', e => {
    const ck = e.target.closest('.mck');
    if (ck && ck.dataset.pid) {
      if (ck.checked) picked.set(ck.dataset.pid, ck.dataset.name); else picked.delete(ck.dataset.pid);
      pickBar(); return;
    }
    if (ck) {
      const i = mergeSel.findIndex(x => x.id === ck.dataset.mid);
      if (ck.checked) { if (i < 0) mergeSel.push({id: ck.dataset.mid, name: ck.dataset.name}); }
      else if (i >= 0) mergeSel.splice(i, 1);
      mergeBar(); drawList(); return;
    }
    const r = e.target.closest('.row'); if (r) open(r.dataset.id);
  });
  $('rows').addEventListener('keydown', e => { if (e.key === 'Enter' && !e.target.closest('.mck')) { const r = e.target.closest('.row'); if (r) open(r.dataset.id); } });
  $('rows').addEventListener('scroll', e => { const r = e.currentTarget; if (!$('moreWrap').hidden && r.scrollTop + r.clientHeight > r.scrollHeight - 300 && list.rows.length >= shown) { shown += pageSize; refreshList(); } });

  // ---- the card ----

  const sec = (title, ...kids) => h('div', {class: 'sec'}, h('h3', null, title), ...kids);
  const copyLine = (shownText, copy, icon) => h('div', {class: 'copyline'}, h('span', {class: 'mono', data: icon ? {icon} : {}}, shownText), h('button', {type: 'button', data: {copy}}, 'Copy'));
  const bare = u => u.replace(/^https?:\/\/(www\.)?/, '');
  // Only web links become links. Anything else a record holds under "links" is shown as plain text.
  const linkLine = u => /^https?:\/\//i.test(u) ? h('div', null, h('a', {href: u, target: '_blank', rel: 'noopener noreferrer'}, bare(u))) : h('div', {class: 'plainlink'}, u);

  function entryForm(e) {
    const t = e ? e.type : fallback('interaction_type');
    return h('form', {class: 'logform', data: {edit: e ? e.id : ''}},
      h('input', {type: 'date', name: 'date', value: e ? e.date : today(), 'aria-label': 'Date'}),
      h('select', {name: 'type', 'aria-label': 'Kind', value: t}, withCurrent('interaction_type', t).map(o => h('option', {value: o.key}, o.label))),
      h('textarea', {name: 'text', rows: '1', placeholder: 'What happened', 'aria-label': 'What happened', value: e ? e.text : ''}),
      h('span', {class: 'lf-x'}, h('button', {type: 'submit', class: 'primary'}, e ? 'Save' : 'Add'), e ? h('button', {type: 'button', data: {lcancel: '1'}}, 'Cancel') : null));
  }
  function historyKids(editing) {
    const log = card.history || [];
    const kinds = [...new Set(log.map(l => label('interaction_type', l.type)))];
    const sum = log.length ? `${log.length} ${many(log.length, 'interaction', 'interactions')} \u00b7 last ${log[0].date}${kinds.length ? ' \u00b7 ' + kinds.join(', ') : ''}` : 'Nothing logged yet. Add calls, meetups, DMs and favours as bullets.';
    const items = log.map(l => l.id === editing ? h('li', null, entryForm(l)) : h('li', null,
      h('div', {class: 'lg-t'}, h('span', {class: 'lg-d'}, l.date || 'no date'), h('span', {class: 'lg-k'}, label('interaction_type', l.type)), l.text),
      h('div', {class: 'lg-b'}, h('button', {type: 'button', data: {ledit: l.id}, 'aria-label': 'Edit this entry'}, 'Edit'), h('button', {type: 'button', class: 'danger', data: {ldel: l.id}, 'aria-label': 'Remove this entry'}, '\u00d7'))));
    return [h('h3', null, 'Relationship history'), h('p', {class: 'logsum'}, sum), items.length ? h('ul', {class: 'log'}, items) : null, entryForm(null)];
  }
  function inviteKids() {
    const inv = card.invite || {};
    if (inv.subscribed) return [h('h3', null, 'Newsletter'), h('div', {class: 'note'}, inv.newsletter ? `Subscribed to ${inv.newsletter}.` : 'Subscribed to your newsletter.')];
    if (!inv.ready) return [];
    return [h('h3', null, 'Newsletter invite'), h('textarea', {id: 'nlText', rows: String(Math.min(12, (inv.text || '').split('\n').length + 2)), 'aria-label': 'Invite draft', value: inv.text || ''}),
      h('div', {class: 'formbtns'}, h('button', {type: 'button', data: {copyNl: '1'}}, 'Copy invite'), h('button', {type: 'button', id: 'nlSent', class: 'primary'}, 'I sent it')),
      h('div', {class: 'note'}, 'Edit it so it sounds like you, then send it yourself. Nothing is sent from here.')];
  }
  const channelKids = () => { const on = card.contact.fields.channels || []; return [h('h3', null, 'Where you\u2019ve talked'), h('div', {class: 'channels'}, withCurrent('channel', '').concat(vocab('channel').filter(o => !o.active && on.includes(o.key))).map(o => h('button', {type: 'button', class: 'chip', data: {ch: o.key}, 'aria-pressed': String(on.includes(o.key))}, o.label)))]; };
  const savedLine = () => card.saved_at ? 'Saved ' + new Date(card.saved_at).toLocaleString() : 'Changes save automatically.';

  // ---- the owner's own fields ----

  // rolly's own fields have fixed places on the card. The fields the owner added in the set-up
  // screens are drawn from their definitions, so a new field needs no code here.
  const extraFields = layer => boot.meta.fields.filter(f => !f.system && f.active && f.on_card && f.layer === layer).sort((a, b) => a.rank - b.rank);
  const isBlank = v => v === undefined || v === null || v === '' || v === false || (Array.isArray(v) && !v.length);
  function shownValue(f, v) {
    switch (f.type) {
      case 'choice': return label(f.vocab_key, v);
      case 'multi_choice': return v.map(k => label(f.vocab_key, k)).join(', ');
      case 'list': case 'email_list': return v.join(', ');
      case 'link_list': return v.map(linkLine);
      case 'bool': return 'Yes';
      case 'long_text': return h('div', {class: 'pre'}, v);
    }
    return String(v);
  }
  function fieldInput(f, v, id) {
    const p = {id, data: {xf: f.key}};
    switch (f.type) {
      case 'long_text': return h('textarea', {...p, rows: '3', value: v || ''});
      case 'list': case 'email_list': case 'link_list': return h('textarea', {...p, rows: '2', placeholder: 'One per line', value: (v || []).join('\n')});
      case 'date': return h('input', {...p, type: 'date', value: v || ''});
      case 'number': return h('input', {...p, type: 'number', step: 'any', value: v === undefined || v === null ? '' : String(v)});
      case 'bool': return h('input', {...p, type: 'checkbox', class: 'mck', checked: !!v});
      case 'choice': return h('select', {...p, value: v || ''}, h('option', {value: ''}, 'Not set'), withCurrent(f.vocab_key, v).map(o => h('option', {value: o.key}, o.label)));
      case 'multi_choice': {
        const on = v || [];
        return h('span', {...p, class: 'channels', role: 'group', 'aria-labelledby': id + '_l'},
          choices(f.vocab_key).concat(vocab(f.vocab_key).filter(o => !o.active && on.includes(o.key))).map(o => h('label', {class: 'xck'}, h('input', {type: 'checkbox', value: o.key, checked: on.includes(o.key)}), o.label)));
      }
    }
    return h('input', {...p, type: 'text', value: v || ''});
  }
  function fieldValue(f, el) {
    switch (f.type) {
      case 'list': case 'email_list': case 'link_list': return lines(el);
      case 'number': return el.value.trim() === '' ? null : Number(el.value);
      case 'bool': return el.checked;
      case 'multi_choice': return [...el.querySelectorAll('input:checked')].map(i => i.value);
      case 'text': return el.value.trim();
    }
    return el.value;
  }
  const fieldLabelFor = (f, id) => h('label', f.type === 'multi_choice' ? {id: id + '_l'} : {for: id}, f.label);

  // What Hunter said about this person: what it filled, and what it says differently.
  function hunterSec(c) {
    const box = (...kids) => h('div', {class: 'sec'}, h('h3', null, 'Hunter'), ...kids);
    const x = c.hunter;
    if (!x) {
      return lastHunter && lastHunter.id === c.id ? box(h('div', {class: 'note'}, 'Removed. ', h('button', {type: 'button', data: {hundo: '1'}}, 'Undo'))) : null;
    }
    const names = keys => keys.map(k => fieldLabel(k).toLowerCase()).join(', ');
    const how = [x.date && (x.name ? 'Hunter calls them ' + x.name + ' \u00b7 ' : '') + 'looked up ' + x.date, x.score ? 'score ' + x.score : '', x.email === 'inferred' ? 'the email is a guess from the company\u2019s pattern' : x.email === 'found' ? 'the email was found on a public page' : ''].filter(Boolean).join(' \u00b7 ');
    return box(
      h('div', {class: 'note'}, how),
      x.filled.length ? h('div', {class: 'note fg'}, 'Filled in: ' + names(x.filled) + '.') : null,
      x.says.map(s => h('div', {class: 'copyline'}, h('span', null, 'Hunter says ' + fieldLabel(s.field).toLowerCase() + ': ', h('b', null, s.value)),
        h('button', {type: 'button', data: {haccept: s.field, hvalue: s.value}, 'aria-label': 'Use ' + s.value}, 'Use this'))),
      h('div', null, h('button', {type: 'button', class: 'danger', data: {hremove: '1'}}, 'Remove Hunter\u2019s data')));
  }

  function drawCard(opts) {
    comparing = false; drawnShape = JSON.stringify(boot.meta);
    const c = card.contact, f = c.fields, row = card.row;
    const list = k => f[k] || [];
    const closeness = f.closeness || fallback('closeness'), status = f.status || fallback('status');
    const chat = fieldLabel('chat_handle');
    const who = [f.role, f.company, f.location].filter(Boolean).join(' \u00b7 ') || 'No role or company listed';
    const sources = (c.memberships || []).map(mem => h('div', {class: 'prog'},
      h('b', null, label('source', mem.source) + (mem.detail ? ' \u00b7 ' + mem.detail : '')),
      h('span', null, `Seen in ${(mem.seen_in || []).join(', ')}${mem.posts ? ` \u00b7 ${mem.posts} ${many(mem.posts, 'post', 'posts')}` : ''}${mem.last_seen ? ` \u00b7 last ${mem.last_seen}` : ''}`)));
    const emails = list('emails').length ? list('emails').map(e => copyLine(e, e, 'email')) : h('div', {class: 'note'}, 'No email found yet.');
    const merged = (c.merged || []).length ? sec('Merged records',
      c.merged.map(r => h('div', {class: 'copyline'}, h('span', null, (r.name || 'Unknown') + ' ', h('span', {class: 'note'}, 'merged ' + new Date(r.at || 0).toISOString().slice(0, 10))), h('button', {type: 'button', data: {unmerge: r.id}}, 'Unmerge'))),
      h('div', {class: 'note'}, 'Their details are combined into this record. Unmerge brings the other record back and takes out what it added to the log and notes.')) : null;
    const invite = inviteKids();
    const aboutThem = extraFields('record'), myMarks = extraFields('mine');
    const filled = aboutThem.filter(x => !isBlank(f[x.key]));
    const log = card.history || [];
    const about = [
      f.linkedin_headline ? sec('LinkedIn headline', h('div', {class: 'note fg'}, f.linkedin_headline)) : null,
      f.linkedin_about ? sec('LinkedIn about', h('div', {class: 'note fg pre'}, f.linkedin_about)) : null,
      filled.length ? sec('More about them', h('dl', {class: 'kv'}, filled.map(x => [h('dt', null, x.label), h('dd', null, shownValue(x, f[x.key]))]))) : null,
      myMarks.length ? h('div', {class: 'sec', id: 'xfSec'}, h('h3', null, 'Your fields'), h('div', {class: 'xfs'}, myMarks.map(x => h('div', {class: 'xf'}, fieldLabelFor(x, 'm_' + x.key), fieldInput(x, f[x.key], 'm_' + x.key))))) : null,
      merged,
      list('merge_notes').length ? h('div', {class: 'note'}, `Merged from: ${list('merge_notes').join('; ')}. These were tidied up before the import.`) : null,
    ].filter(Boolean);
    fill($('card'),
      h('div', {class: 'cardhead'},
        // The picture is the way to add or change the photo: orange ring, small camera.
        h('button', {type: 'button', id: 'photoBtn', class: 'avbtn', 'aria-label': c.photo ? 'Change photo' : 'Add photo', title: c.photo ? 'Change photo' : 'Add photo'},
          avatar(row, 56), h('span', {class: 'cam', data: {icon: 'photo'}})),
        h('div', {class: 'fill'}, h('h2', null, f.name || 'New contact', c.hunter ? h('span', {class: 'tag hu', data: {icon: 'filled'}}, 'Hunter') : null),
          h('div', {class: 'who'}, who),
          c.edited ? h('div', {class: 'note'}, 'Details edited by you.') : null,
          c.staff ? h('div', {class: 'warn'}, `${f.staff_group || 'Community'} staff: not an outreach target.`) : null)),
      h('div', {class: 'cardtop'},
        h('label', {class: 'xck'}, 'Closeness', h('select', {id: 'closeness', value: closeness}, withCurrent('closeness', closeness).map(o => h('option', {value: o.key}, o.label)))),
        h('label', {class: 'xck'}, 'Status', h('select', {id: 'status', 'aria-label': 'Outreach status', value: status}, withCurrent('status', status).map(o => h('option', {value: o.key}, o.label)))),
        h('span', {class: 'grow'}),
        c.photo && c.photo.origin === 'mine' ? h('button', {type: 'button', id: 'photoRm', class: 'danger'}, 'Remove my photo') : null,
        h('input', {type: 'file', id: 'photoFile', accept: 'image/*', hidden: true, 'aria-label': 'Choose a photo'}),
        h('button', {type: 'button', id: 'editBtn'}, 'Edit details'), !c.hidden && h('button', {type: 'button', id: 'fillOne'}, 'Fill gaps'), !c.hidden && h('button', {type: 'button', id: 'colleaguesBtn'}, 'Find colleagues'), h('button', {type: 'button', id: 'hideBtn'}, c.hidden ? 'Unhide' : 'Hide from list')),
      h('form', {id: 'editForm', hidden: !(opts && opts.edit)},
        h('label', {for: 'f_n'}, 'Name'), h('input', {id: 'f_n', value: f.name || ''}),
        h('label', {for: 'f_e'}, 'Emails, one per line'), h('textarea', {id: 'f_e', rows: '2', value: list('emails').join('\n')}),
        h('label', {for: 'f_r'}, 'Role / headline'), h('input', {id: 'f_r', value: f.role || ''}),
        h('label', {for: 'f_c'}, 'Company'), h('input', {id: 'f_c', value: f.company || ''}),
        h('label', {for: 'f_l'}, 'Location'), h('input', {id: 'f_l', value: f.location || ''}),
        h('label', {for: 'f_t'}, 'Phone numbers, one per line'), h('textarea', {id: 'f_t', rows: '2', value: list('phones').join('\n')}),
        h('label', {for: 'f_d'}, chat), h('input', {id: 'f_d', value: f.chat_handle || ''}),
        h('label', {for: 'f_k'}, 'Links, one per line (LinkedIn, Instagram, website, WhatsApp)'), h('textarea', {id: 'f_k', rows: '3', value: list('links').join('\n')}),
        h('label', {for: 'f_p'}, 'Sources, one per line as Source | cohort'), h('textarea', {id: 'f_p', rows: '3', value: (c.memberships || []).map(mem => label('source', mem.source) + (mem.detail ? ' | ' + mem.detail : '')).join('\n')}),
        aboutThem.map(x => [fieldLabelFor(x, 'x_' + x.key), fieldInput(x, f[x.key], 'x_' + x.key)]),
        h('div', {class: 'formbtns'}, h('button', {type: 'submit', class: 'primary'}, 'Save details'), h('button', {type: 'button', id: 'cancelEdit'}, 'Cancel'), c.edited ? h('button', {type: 'button', id: 'resetEdit'}, 'Restore original') : null)),
      h('div', {class: 'subtabs', role: 'tablist', 'aria-label': 'Parts of the card'}, TABS.map(([key, words]) =>
        h('button', {type: 'button', role: 'tab', id: 'tab-' + key, 'aria-controls': 'pane-' + key, 'aria-selected': String(key === cardTab), tabindex: key === cardTab ? '0' : '-1', data: {tab: key}},
          words, key === 'history' ? h('span', {class: 'count', id: 'logCount'}, log.length ? String(log.length) : '') : null))),
      pane('contact',
        sec('Reach them', emails,
          list('phones').map(p => copyLine(p, p, 'phone')),
          list('other_emails').length ? h('div', {class: 'note'}, 'Also mentioned in their posts: ', h('span', {class: 'mono'}, list('other_emails').join(', '))) : null,
          f.chat_handle ? copyLine(`${chat} ${f.chat_handle}`, f.chat_handle) : null,
          list('links').map(linkLine)),
        sec('How you know them', sources, list('evidence').length ? h('ul', {class: 'ev'}, list('evidence').map(v => h('li', null, v))) : null),
        hunterSec(c)),
      pane('history',
        h('div', {class: 'sec', id: 'logSec'}, historyKids()),
        sec('Other notes', h('textarea', {id: 'note', 'aria-label': 'Other notes', placeholder: 'What they need, family, interests, anything to remember', value: f.note || ''}))),
      pane('outreach',
        h('div', {class: 'sec', id: 'chSec'}, channelKids()),
        h('div', {class: 'sec', id: 'nlSec', hidden: !invite.length}, invite)),
      pane('about', about.length ? about : h('div', {class: 'note'}, 'Nothing more about them yet.')),
      h('div', {class: 'note', id: 'saveState'}, savedLine()));
  }
  const TABS = [['contact', 'Contact'], ['history', 'History'], ['outreach', 'Outreach'], ['about', 'Details']];
  const pane = (key, ...kids) => h('div', {class: 'pane', id: 'pane-' + key, role: 'tabpanel', 'aria-labelledby': 'tab-' + key, hidden: key !== cardTab}, ...kids);
  function showTab(key) {
    cardTab = key;
    for (const [k] of TABS) {
      const tab = $('tab-' + k), on = k === key;
      tab.setAttribute('aria-selected', String(on)); tab.tabIndex = on ? 0 : -1;
      $('pane-' + k).hidden = !on;
    }
  }
  const emptyCard = () => { comparing = false; card = null; cardJSON = ''; fill($('card'), h('div', {class: 'empty'}, EMPTY_CARD)); };
  const saved = text => { const ss = $('saveState'); if (ss) ss.textContent = text; };

  async function loadCard(id) { const got = await api('GET', '/api/people/' + encodeURIComponent(id)); return got; }
  async function open(id, opts) {
    flushNote();
    let got;
    try { got = await loadCard(id); }
    catch (err) { if (!(err instanceof SignedOut)) $('dbState').textContent = 'Couldn\u2019t open that person: ' + say(err); return; }
    if (!boot) return;
    sel = id; card = got; cardJSON = JSON.stringify(got); lastRemoved = null;
    drawCard(opts); markSelected();
    if (innerWidth <= 860) $('card').scrollIntoView({behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth'});
  }
  // After a change to the history: take the new facts and redraw only the parts they touch, so the
  // note box and whatever else is being typed are left alone.
  async function reloadParts(editing) {
    const id = sel;
    const got = await loadCard(id);
    if (sel !== id || comparing) return;
    card = got; cardJSON = JSON.stringify(got);
    const log = $('logSec'); if (log) fill(log, historyKids(editing));
    const count = $('logCount'); if (count) count.textContent = got.history && got.history.length ? String(got.history.length) : '';
    const nl = $('nlSec'); if (nl) { const kids = inviteKids(); nl.hidden = !kids.length; fill(nl, kids); }
    const ch = $('chSec'); if (ch) fill(ch, channelKids());
  }

  // A change to one of the owner's marks. The card is not redrawn: the control already shows it.
  async function setMine(id, field, value) {
    try { await api('POST', `/api/people/${encodeURIComponent(id)}/mine`, {field, value}); if (sel === id) saved('Saved'); }
    catch (err) { if (sel === id && !(err instanceof SignedOut)) saved('Couldn\u2019t save: ' + say(err)); }
    refreshList();
  }
  function flushNote() { if (!notePending) return; clearTimeout(noteTimer); const {id, value} = notePending; notePending = null; return setMine(id, 'note', value); }
  // act runs a change that redraws the card afterwards.
  async function act(fn, opts) {
    const id = sel;
    try { await fn(); }
    catch (err) { if (!(err instanceof SignedOut)) saved('Couldn\u2019t save: ' + say(err)); return false; }
    refreshList();
    if (sel === id) await open(id, opts);
    return true;
  }
  const person = id => '/api/people/' + encodeURIComponent(id);
  const lines = el => el.value.split(/\n+/).map(s => s.trim()).filter(Boolean);

  // The fill-gaps steps live in fill.js. They are told who is chosen: one person, the people ticked
  // in the list, or the whole list as filtered now.
  const openFill = (who, title) => document.dispatchEvent(new CustomEvent('rolly:fill', {detail: {who, title}}));
  const wholeList = () => ({q: st.q, sources: [...st.sources], view: st.view, details: st.details, staff: !st.hideStaff});
  function pickBar() {
    $('pickBar').hidden = !pickMode; if (!pickMode) return;
    const n = picked.size;
    $('pickInfo').textContent = n === 0 ? 'Tick the people to fill gaps for.' : n === 1 ? '1 person ticked.' : n + ' people ticked.';
    $('pickGo').disabled = n === 0;
    $('pickAll').textContent = 'Use the whole list (' + list.total + ')';
  }
  function setPick(on) {
    pickMode = on;
    if (!on) picked.clear();
    $('fillBtn').setAttribute('aria-pressed', String(on));
    pickBar();
  }
  // Ticking and merging share the list's boxes, so only one is on at a time.
  $('fillBtn').addEventListener('click', async () => {
    if (pickMode) { setPick(false); drawList(); return; }
    // A run still going, or Hunter not set up, is shown first: there is nothing to tick for yet.
    const now = await api('GET', '/api/enrich').catch(() => null);
    if (now && (!now.ready || now.run && (now.run.working || now.run.state === 'paused'))) { openFill({}, 'Fill gaps'); return; }
    if (mergeMode) $('mergeMode').click();
    setPick(true); drawList();
  });
  $('pickGo').addEventListener('click', () => { if (picked.size) openFill({ids: [...picked.keys()]}, 'Fill gaps for ' + (picked.size === 1 ? [...picked.values()][0] : picked.size + ' people')); });
  $('pickAll').addEventListener('click', () => openFill(wholeList(), 'Fill gaps for the whole list'));
  $('pickClear').addEventListener('click', () => { picked.clear(); pickBar(); drawList(); });
  document.addEventListener('rolly:filling', () => { setPick(false); drawList(); });
  $('card').addEventListener('click', e => {
    if (e.target.closest('#colleaguesBtn') && card) document.dispatchEvent(new CustomEvent('rolly:colleagues', {detail: {id: sel, name: card.contact.fields.name || 'this person'}}));
  });
  document.addEventListener('rolly:changed', poll);

  $('card').addEventListener('click', async e => {
    const t = e.target;
    if (t.closest('#fillOne') && card) { openFill({id: sel}, 'Fill gaps for ' + card.contact.fields.name); return; }
    if (t.id === 'editBtn') { $('editForm').hidden = !$('editForm').hidden; if (!$('editForm').hidden) $('f_n').focus(); return; }
    if (t.id === 'cancelEdit') { $('editForm').hidden = true; return; }
    if (t.id === 'hideBtn' && sel) { const hide = !card.contact.hidden; act(() => api('POST', person(sel) + '/hidden', {hidden: hide})); return; }
    const use = t.closest('[data-haccept]');
    if (use && sel) { act(() => api('POST', person(sel) + '/hunter/accept', {field: use.dataset.haccept, value: use.dataset.hvalue})); return; }
    if (t.closest('[data-hremove]') && sel) {
      if (!confirm('Remove what Hunter said about this person? Anything you chose to use stays.')) return;
      const id = sel; act(async () => { const res = await api('DELETE', person(id) + '/hunter'); lastHunter = {id, change: res.change}; }); return;
    }
    if (t.closest('[data-hundo]') && lastHunter) { const {change} = lastHunter; lastHunter = null; act(() => api('POST', '/api/undo', {change})); return; }
    if (t.id === 'resetEdit' && sel) { act(() => api('POST', person(sel) + '/restore', {})); return; }
    if (t.closest('#photoBtn')) { $('photoFile').click(); return; }
    if (t.id === 'photoRm' && sel) { act(() => api('DELETE', person(sel) + '/photo')); return; }
    const nl = t.closest('[data-copy-nl]');
    if (nl) { const p = navigator.clipboard ? navigator.clipboard.writeText($('nlText').value) : Promise.reject(new Error('no clipboard')); p.then(() => { nl.textContent = 'Copied'; }, () => { nl.textContent = 'Select it'; }); return; }
    if (t.id === 'nlSent' && sel) { act(() => api('POST', person(sel) + '/invite-sent', {})); return; }
    const tab = t.closest('[data-tab]');
    if (tab) { showTab(tab.dataset.tab); return; }
    const le = t.closest('[data-ledit]');
    if (le && sel) { fill($('logSec'), historyKids(le.dataset.ledit)); const i = $('logSec').querySelector('li textarea[name=text]'); if (i) i.focus(); return; }
    if (t.closest('[data-lcancel]') && sel) { fill($('logSec'), historyKids()); return; }
    const ld = t.closest('[data-ldel]');
    if (ld && sel) {
      const id = sel;
      try { const res = await api('DELETE', `${person(id)}/log/${encodeURIComponent(ld.dataset.ldel)}`); lastRemoved = {id, change: res.change}; await reloadParts(); }
      catch (err) { if (!(err instanceof SignedOut)) saved('Couldn\u2019t save: ' + say(err)); return; }
      if (sel === id && lastRemoved && lastRemoved.change) $('logSec').append(h('div', {class: 'note'}, 'Entry removed. ', h('button', {type: 'button', data: {lundo: '1'}}, 'Undo')));
      refreshList(); return;
    }
    if (t.closest('[data-lundo]') && lastRemoved) {
      const {change} = lastRemoved; lastRemoved = null;
      try { await api('POST', '/api/undo', {change}); await reloadParts(); }
      catch (err) { if (!(err instanceof SignedOut)) saved('Couldn\u2019t undo: ' + say(err)); }
      refreshList(); return;
    }
    const cp = t.closest('[data-copy]');
    if (cp) { const p = navigator.clipboard ? navigator.clipboard.writeText(cp.dataset.copy) : Promise.reject(new Error('no clipboard')); p.then(() => { cp.textContent = 'Copied'; }, () => { cp.textContent = 'Select it'; }); return; }
    if (t.id === 'mergeDo') { const c = $('card').querySelector('input[name=mprim]:checked'); if (!c) return; const others = mergeSel.map(x => x.id).filter(id => id !== c.value); if (others.length) doMerge(c.value, others); return; }
    if (t.id === 'mergeCancel') { if (sel) open(sel); else emptyCard(); return; }
    const un = t.closest('[data-unmerge]');
    if (un && sel) { act(() => api('POST', '/api/unmerge', {primary: sel, secondary: un.dataset.unmerge})); return; }
    const b = t.closest('[data-ch]'); if (!b || !sel) return;
    const set = new Set(card.contact.fields.channels || []);
    set.has(b.dataset.ch) ? set.delete(b.dataset.ch) : set.add(b.dataset.ch);
    card.contact.fields.channels = [...set]; b.setAttribute('aria-pressed', String(set.has(b.dataset.ch)));
    setMine(sel, 'channels', [...set]);
  });
  // A new rating or status can make someone ready for an invite, or no longer ready.
  async function syncInvite() { if (!sel || comparing) return; try { await reloadParts(); } catch { /* the next refresh will catch up */ } }

  $('card').addEventListener('change', async e => {
    const xf = e.target.closest('#xfSec [data-xf]');
    if (xf && sel) {
      const def = boot.meta.fields.find(f => f.key === xf.dataset.xf);
      if (def) { const v = fieldValue(def, xf); card.contact.fields[def.key] = v; await setMine(sel, def.key, v); }
      return;
    }
    if (e.target.id === 'closeness' && sel) { card.contact.fields.closeness = e.target.value; await setMine(sel, 'closeness', e.target.value); syncInvite(); return; }
    if (e.target.id === 'status' && sel) { card.contact.fields.status = e.target.value; await setMine(sel, 'status', e.target.value); syncInvite(); return; }
    if (e.target.id !== 'photoFile' || !sel) return;
    const f = e.target.files && e.target.files[0]; e.target.value = ''; if (!f) return;
    const id = sel;
    let blob;
    try { blob = await toThumb(f, 96); }
    catch (err) { saved('Couldn\u2019t use that image: ' + ((err && err.message) || 'try another file')); return; }
    try { await api('PUT', person(id) + '/photo', blob); }
    catch (err) { if (!(err instanceof SignedOut)) saved('Couldn\u2019t save: ' + say(err)); return; }
    refreshList(); if (sel === id) open(id);
  });
  // The photo is cropped to a square from the middle and shrunk here, in the browser, as on the page.
  async function toThumb(file, px) {
    const bmp = await createImageBitmap(file); const s = Math.min(bmp.width, bmp.height);
    const c = document.createElement('canvas'); c.width = c.height = px;
    c.getContext('2d').drawImage(bmp, (bmp.width - s) / 2, (bmp.height - s) / 2, s, s, 0, 0, px, px);
    return new Promise((ok, no) => c.toBlob(b => b ? ok(b) : no(new Error('try another file')), 'image/jpeg', 0.8));
  }

  $('card').addEventListener('submit', async e => {
    e.preventDefault();
    if (e.target.classList.contains('logform') && sel) {
      const f = e.target, F = n => f.elements.namedItem(n); const text = F('text').value.trim(); if (!text) { F('text').focus(); return; }
      const id = sel, editId = f.dataset.edit; const body = {date: F('date').value || today(), type: F('type').value, text};
      try {
        if (editId) await api('PUT', `${person(id)}/log/${encodeURIComponent(editId)}`, body); else await api('POST', person(id) + '/log', body);
        lastRemoved = null; await reloadParts(); saved('Saved');
      } catch (err) { if (!(err instanceof SignedOut)) saved('Couldn\u2019t save: ' + say(err)); return; }
      refreshList();
      if (!editId) { const t = $('logSec').querySelector(':scope > .logform textarea[name=text]'); if (t) t.focus(); }
      return;
    }
    if (e.target.id !== 'editForm' || !sel) return;
    const text = id => $(id).value.trim();
    const body = {
      fields: {name: text('f_n'), emails: lines($('f_e')), role: text('f_r'), company: text('f_c'), location: text('f_l'), chat_handle: text('f_d'), phones: lines($('f_t')), links: lines($('f_k'))},
      sources: lines($('f_p')).map(l => { const [n, c] = l.split('|').map(s => s.trim()); return {source: n, detail: c || ''}; }),
    };
    for (const x of extraFields('record')) { const el = $('x_' + x.key); if (el) body.fields[x.key] = fieldValue(x, el); }
    const ok = await act(() => api('POST', person(sel) + '/edit', body), {edit: true});
    if (ok) { $('editForm').hidden = true; reboot(); }  // a new source name becomes a new choice in the list
  });
  $('card').addEventListener('input', e => {
    if (e.target.id !== 'note' || !sel) return;
    notePending = {id: sel, value: e.target.value}; clearTimeout(noteTimer);
    noteTimer = setTimeout(flushNote, 700);
  });
  $('card').addEventListener('keydown', e => {
    const tab = e.target.closest('[data-tab]'); if (!tab) return;
    const i = TABS.findIndex(x => x[0] === tab.dataset.tab);
    const next = {ArrowLeft: i - 1, ArrowRight: i + 1, Home: 0, End: TABS.length - 1}[e.key];
    if (next === undefined) return;
    e.preventDefault(); const key = TABS[(next + TABS.length) % TABS.length][0]; showTab(key); $('tab-' + key).focus();
  });
  $('card').addEventListener('keydown', e => { if (e.target.tagName === 'TEXTAREA' && e.target.name === 'text' && e.key === 'Enter' && !e.shiftKey && !e.isComposing && e.target.form) { e.preventDefault(); e.target.form.requestSubmit(); } });

  $('addContact').addEventListener('click', async () => {
    try { const res = await api('POST', '/api/people', {}); await refreshList(); await open(res.id, {edit: true}); const n = $('f_n'); if (n) n.select(); }
    catch (err) { if (!(err instanceof SignedOut)) $('dbState').textContent = 'Couldn\u2019t add a contact: ' + say(err); }
  });

  // ---- merging ----

  const MERGE_MOST = 20;
  function mergeBar() {
    $('mergeBar').hidden = !mergeMode; if (!mergeMode) return;
    const names = mergeSel.map(x => x.name || 'Unknown');
    const n = mergeSel.length;
    $('mergeInfo').textContent = n === 0 ? 'Tick the people who are the same person.' : n === 1 ? `Selected: ${names[0]}. Tick at least one more.` : n > MERGE_MOST ? `${n} ticked. Merge at most ${MERGE_MOST} at a time.` : `${n} selected: ${names.join(', ')}.`;
    $('mergeGo').disabled = n < 2 || n > MERGE_MOST;
  }
  $('mergeMode').addEventListener('click', e => { if (!mergeMode && pickMode) setPick(false); mergeMode = !mergeMode; if (!mergeMode) mergeSel.length = 0; e.currentTarget.setAttribute('aria-pressed', String(mergeMode)); mergeBar(); drawList(); });
  $('mergeClear').addEventListener('click', () => { mergeSel.length = 0; mergeBar(); drawList(); });
  $('mergeGo').addEventListener('click', async () => {
    if (mergeSel.length < 2) return;
    let pre;
    try { pre = await api('GET', '/api/merge?' + mergeSel.map(x => 'id=' + encodeURIComponent(x.id)).join('&')); }
    catch (err) { if (!(err instanceof SignedOut)) $('mergeInfo').textContent = 'Couldn\u2019t compare them: ' + say(err); return; }
    flushNote(); comparing = true;
    const col = side => {
      const c = side.contact, f = c.fields, n = c.interactions || 0;
      const li = (f.links || []).find(u => /linkedin\.com\/in\//i.test(u));
      return h('label', {class: 'mcol'},
        h('span', null, h('input', {type: 'radio', name: 'mprim', value: c.id, checked: c.id === pre.suggested}), ' ', h('b', null, 'Keep as the main record')),
        h('span', {class: 'phrow'}, avatar(side.row, 40), h('span', null, h('b', null, f.name), h('br'), h('span', {class: 'note'}, [f.role, f.company].filter(Boolean).join(' \u00b7 ') || 'No role or company'))),
        h('span', {class: 'note'}, 'Emails: ' + ((f.emails || []).join(', ') || 'none')),
        h('span', {class: 'note'}, 'LinkedIn: ' + (li ? bare(li) : 'none')),
        h('span', {class: 'note'}, 'Sources: ' + ((c.memberships || []).map(mem => label('source', mem.source)).join(', ') || 'none')),
        h('span', {class: 'note'}, `${n} logged ${many(n, 'interaction', 'interactions')} \u00b7 closeness ${label('closeness', f.closeness || fallback('closeness'))}${f.note ? ' \u00b7 has notes' : ''}`));
    };
    fill($('card'), sec(`Merge ${pre.sides.length} records`,
      h('p', {class: 'note'}, 'Pick the record to keep as the main one. The others are folded into it: emails, links, sources, interaction log, notes and photo are combined, empty fields are filled from them, and they leave the list. Nothing is deleted, and you can unmerge each one later from the main record.'),
      h('div', {class: 'mgrid'}, pre.sides.map(col)),
      h('div', {class: 'formbtns'}, h('button', {type: 'button', class: 'primary', id: 'mergeDo'}, 'Merge'), h('button', {type: 'button', id: 'mergeCancel'}, 'Cancel')),
      h('div', {class: 'note', id: 'saveState'})));
    if (innerWidth <= 860) $('card').scrollIntoView({behavior: 'auto'});
  });
  async function doMerge(primary, others) {
    try { await api('POST', '/api/merge', {primary, others}); }
    catch (err) { if (!(err instanceof SignedOut)) saved('Couldn\u2019t merge: ' + say(err)); return; }
    mergeSel.length = 0; mergeMode = false; $('mergeMode').setAttribute('aria-pressed', 'false'); mergeBar();
    await refreshList(); await open(primary);
  }

  // ---- importing and exporting ----

  async function importFile(kind, f) {
    return api('POST', '/api/import/' + kind, f, {'X-Rolly-File-Name': encodeURIComponent(f.name), 'Content-Type': 'application/octet-stream'});
  }
  const backupNote = res => (res.backup ? ' A backup was saved first.' : '') + (res.warning ? ' ' + res.warning : '');
  $('importLi').addEventListener('click', () => $('liFile').click());
  $('liFile').addEventListener('change', async e => {
    const f = e.target.files && e.target.files[0]; e.target.value = ''; if (!f) return;
    job('Saving a backup, then reading ' + f.name + '\u2026');
    try {
      const res = await importFile('linkedin', f), s = res.summary;
      job(`Imported ${f.name}: ${num(s.linkedin_in_file)} rows, ${num(s.linkedin_added)} new, ${num(s.linkedin_updated)} already here.${s.linkedin_redacted ? ` ${num(s.linkedin_redacted)} rows in the file have no name or link (LinkedIn withholds them) and were skipped.` : ''}${backupNote(res)}`);
    } catch (err) { if (!(err instanceof SignedOut)) job('Import failed: ' + say(err)); }
    reboot();
  });
  $('importPh').addEventListener('click', () => $('photoJson').click());
  $('photoJson').addEventListener('change', async e => {
    const f = e.target.files && e.target.files[0]; e.target.value = ''; if (!f) return;
    job('Saving a backup, then reading ' + f.name + '\u2026');
    try {
      const res = await importFile('photos', f), s = res.summary;
      job(`Imported ${num(s.photos_stored)} photos from ${f.name}.${s.photos_skipped ? ` ${num(s.photos_skipped)} entries were not usable pictures and were skipped.` : ''}${backupNote(res)}`);
    } catch (err) { if (!(err instanceof SignedOut)) job('Photo import failed: ' + say(err)); }
    reboot();
  });
  $('exportXlsx').addEventListener('click', async () => {
    job('Building the spreadsheet\u2026');
    try {
      const res = await api('GET', '/api/export');
      const name = (/filename="?([^";]+)"?/.exec(res.headers.get('Content-Disposition') || '') || [])[1] || 'rolly-export.xlsx';
      const url = URL.createObjectURL(await res.blob());
      const a = h('a', {href: url, download: name, hidden: true}); document.body.append(a); a.click(); a.remove();
      setTimeout(() => URL.revokeObjectURL(url), 60000);
      job(`Exported ${num(res.headers.get('X-Rolly-Contacts'))} contacts and ${num(res.headers.get('X-Rolly-Interactions'))} logged interactions to ${name}. It holds other people\u2019s personal details: keep it private.`);
    } catch (err) { if (!(err instanceof SignedOut)) job('Export failed: ' + say(err)); }
  });

  // ---- starting, and keeping up with changes made elsewhere ----

  async function loadBoot() {
    boot = await api('GET', '/api/boot');
    pageSize = boot.page_size || 200; revision = boot.revision;
    drawChrome();
  }
  async function reboot() { try { await loadBoot(); await refreshList(); } catch { /* shown elsewhere */ } }

  // busy is true while redrawing the card would throw away something the owner is in the middle of.
  const busy = () => comparing || notePending || (document.activeElement && document.activeElement.closest && document.activeElement.closest('#card')) ||
    ($('editForm') && !$('editForm').hidden) || $('card').querySelector('#logSec li .logform');

  async function poll() {
    if (!boot || document.hidden) return;
    let now;
    try { now = (await api('GET', '/api/revision')).revision; } catch { return; }
    if (now === revision) return;
    revision = now;
    try {
      await loadBoot(); revision = now;
      await refreshList();
      if (!sel || comparing) return;
      let got;
      try { got = await loadCard(sel); } catch { return; }
      const text = JSON.stringify(got), shape = JSON.stringify(boot.meta);
      // The card is drawn again when the person changed, or when the set-up did (a new field, say).
      if ((text === cardJSON && shape === drawnShape) || busy()) return;
      card = got; cardJSON = text; drawCard();
    } catch { /* try again next time */ }
  }

  async function start() {
    try { await loadBoot(); } catch (err) { if (!(err instanceof SignedOut)) showGate('rolly could not start this page: ' + say(err)); return; }
    $('gate').hidden = true; $('app').hidden = false;
    shown = pageSize; emptyCard(); mergeBar();
    await refreshList();
    await openWanted();
  }
  let wanted = null;          // a person another screen asked this one to open
  async function openWanted() {
    if (!wanted || !boot) return;
    const id = wanted; wanted = null;
    await open(id);
  }

  // The sign-in code arrives after the # of the link. It is taken out of the address bar before
  // anything else, so it is not left in the history or in a screenshot.
  async function takeKey() {
    const m = /[#&]key=([^&]+)/.exec(location.hash);
    // Another screen (the pattern reports) can ask for one person's card to be opened.
    const p = /[#&]person=([^&]+)/.exec(location.hash);
    if (p) { try { wanted = decodeURIComponent(p[1]); } catch { wanted = null; } }
    if (location.hash) history.replaceState(null, '', location.pathname);
    if (!m) return false;
    try { await signIn(decodeURIComponent(m[1])); return true; } catch { return false; }
  }
  // Opening the link in a tab that already shows rolly changes only the part after the #.
  addEventListener('hashchange', async () => { if (await takeKey()) await start(); else await openWanted(); });

  (async () => {
    await takeKey();
    await start();
    setInterval(poll, 2000);
    document.addEventListener('visibilitychange', () => { if (!document.hidden) poll(); });
  })();
})();
