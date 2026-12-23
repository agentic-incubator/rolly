// rolly's set-up screens: settings, fields, lists, views, agents, and exporting or importing them.
// The side menu is in admin.html; the icons and help are in admin-help.js.
//
// Like the rolodex page, this never builds HTML out of text: every piece of the screen is made with
// h() below, which puts text in as text. The rules (what may be deleted, which flags a list has,
// which comparisons fit a kind of field) live in the program. This file draws what the program says
// is allowed, sends what the owner picked, and shows the program's answer.
'use strict';
(() => {
  const $ = id => document.getElementById(id);
  const many = (n, one, more) => n === 1 ? one : more;

  // h makes an element. props: class, data {..}, on {event: fn}, value, checked, and any attribute.
  function h(tag, props, ...kids) {
    const el = document.createElement(tag);
    let value;
    for (const [k, v] of Object.entries(props || {})) {
      if (v === null || v === undefined || v === false) continue;
      if (k === 'class') el.className = v;
      else if (k === 'data') { for (const [dk, dv] of Object.entries(v)) if (dv !== null && dv !== undefined) el.dataset[dk] = dv; }
      else if (k === 'on') for (const [ev, fn] of Object.entries(v)) el.addEventListener(ev, fn);
      else if (k === 'value') value = v;
      else if (k === 'checked') el.checked = true;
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
  async function api(method, path, body) {
    const init = {method, headers: {}, credentials: 'same-origin', cache: 'no-store'};
    if (body instanceof Blob) init.body = body;
    else if (body !== undefined) { init.headers['Content-Type'] = 'application/json'; init.body = JSON.stringify(body); }
    let res;
    try { res = await fetch(path, init); }
    catch { throw new Error('rolly is not answering. Is it still running?'); }
    if (res.status === 401) { showGate(); throw new SignedOut('signed out'); }
    const isJSON = (res.headers.get('Content-Type') || '').startsWith('application/json');
    if (!res.ok) { const data = isJSON ? await res.json().catch(() => null) : null; throw new Error((data && data.error) || 'That did not work. Try again.'); }
    return res;
  }
  const json = async (method, path, body) => (await api(method, path, body)).json();

  // ---- state ----

  const SETUP = window.ROLLY_SETUP;
  const TABS = [...$('tabs').querySelectorAll('[data-tab]')].map(b => b.dataset.tab);   // the first is where the page opens
  let boot = null;         // everything rolly sent: metadata, usage, rules, tokens
  let tab = TABS[0];
  let listKey = 'closeness';
  let fieldSel = 'name';   // the field whose details are showing, or ADD
  let viewSel = '';        // the view whose details are showing, or ADD
  const viewDrafts = {};   // views being added or changed, until saved: key -> {label, rows, dirty}
  const drafts = {};       // settings typed but not saved: key -> value
  const ADD = '+';
  let secret = null;       // a token's secret, held only until the owner has copied it
  let older = [];          // changes by agents below the newest page, fetched with "Show older"
  let olderMore = null;    // whether there are more below those; null until "Show older" is used
  let fileResult = null;   // what reading a set-up file did
  let busy = false;
  let doorDraft = null;    // the remote door's address and switch as typed, until saved
  let doorCode = '';       // the code the owner is typing to approve a sign-in
  let doorMay = 'read';    // what the owner picked for it
  let agentTab = 'local';  // which part of the Agents screen is showing
  let models = null;       // the model server's answer, asked for when Meaning search is shown
  let typeModel = false;   // the owner chose to type a model's name instead of picking one
  let hunterNow = null;    // whether there is a Hunter key, and what Hunter last said about it
  let wizard = null;       // the Hunter set-up steps, while they are showing
  let advancedOpen = false;

  function showGate() {
    boot = null; secret = null; fill($('pane')); closeHelp();
    for (const k of Object.keys(drafts)) delete drafts[k];
    for (const k of Object.keys(viewDrafts)) delete viewDrafts[k];
    $('app').hidden = true; $('gate').hidden = false;
  }

  let flashTimer = null;
  function flash(msg, bad) {
    const el = $('flash');
    clearTimeout(flashTimer);
    el.textContent = msg || ''; el.hidden = !msg; el.classList.toggle('bad', !!bad);
    if (msg && !bad) flashTimer = setTimeout(() => { el.hidden = true; }, 6000);
  }

  async function load() {
    boot = await json('GET', '/api/admin');
    older = []; olderMore = null; doorDraft = null; models = null; hunterNow = null;
    $('gate').hidden = true; $('app').hidden = false;
    draw();
  }

  // act sends one change, then asks rolly for the set-up again and redraws. What the owner sees is
  // always what rolly holds, never what this page guessed.
  async function act(fn, done) {
    if (busy) return false;
    busy = true;
    try {
      await fn();
      await load();
      flash(done || 'Saved.');
      return true;
    } catch (err) {
      if (!(err instanceof SignedOut)) {
        flash(err.message, true);
        try { await load(); } catch { /* the message above stands */ }
      }
      return false;
    } finally { busy = false; }
  }

  // ---- reading what rolly sent ----

  const lists = () => Object.values(boot.meta.vocabs).sort((a, b) => (b.system - a.system) || a.label.localeCompare(b.label));
  const listOf = key => boot.meta.vocabs[key] || {key, label: key, options: []};
  const opts = key => [...(listOf(key).options || [])].sort((a, b) => a.rank - b.rank);
  const optLabel = (list, key) => (opts(list).find(o => o.key === key) || {label: key}).label;
  const fields = () => [...boot.meta.fields].sort((a, b) => a.rank - b.rank);
  const fieldOf = key => boot.meta.fields.find(f => f.key === key);
  const views = () => [...boot.meta.views].sort((a, b) => a.rank - b.rank);
  const used = (list, key) => ((boot.usage.options || {})[list] || {})[key] || 0;
  const KIND = {text: 'Short text', long_text: 'Long text', date: 'Date', number: 'Number', bool: 'Yes or no', choice: 'One choice from a list',
    multi_choice: 'Several choices from a list', list: 'Several short texts', link_list: 'Links', email_list: 'Email addresses'};
  const kindLabel = f => (boot.field_types.find(t => t.key === f.type) || {label: KIND[f.type] || f.type}).label;
  const WHOSE = {record: 'About the person', mine: 'Your own mark'};
  const ACCESS = [['none', 'Hidden from agents'], ['read', 'Agents may read it'], ['write', 'Agents may read and change it']];
  const SCOPE = {read: 'Look people up', write: 'Look people up and make everyday changes'};
  const day = ms => ms ? new Date(ms).toLocaleDateString(undefined, {year: 'numeric', month: 'short', day: 'numeric'}) : '';
  const moment = ms => ms ? new Date(ms).toLocaleString(undefined, {month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit'}) : '';

  // ---- small pieces ----

  const check = (label, on, change, extra) => h('label', {class: 'ck'},
    h('input', {type: 'checkbox', checked: on, disabled: extra && extra.disabled, data: {f: extra && extra.f}, on: {change: e => change(e.target.checked)}}), h('span', null, label));
  const pick = (label, value, pairs, change, extra) => h('label', {class: 'pk'}, label && h('span', null, label),
    h('select', {'aria-label': (extra && extra.aria) || label, data: {f: extra && extra.f}, on: {change: e => change(e.target.value)}, value},
      pairs.map(([v, text]) => h('option', {value: v}, text))));
  // A text box that saves when the owner leaves it or presses Enter, and only if it changed.
  const text = (value, aria, save, extra) => h('input', {type: 'text', class: (extra && extra.class) || 'grow', value: value || '', 'aria-label': aria, maxlength: 80,
    placeholder: extra && extra.placeholder, data: {f: extra && extra.f},
    on: {change: e => { const v = e.target.value.trim(); if (v !== (value || '')) save(v); }, keydown: e => { if (e.key === 'Enter') e.target.blur(); }}});
  const mover = (i, n, move, name, f) => h('span', {class: 'mv'},
    h('button', {type: 'button', 'aria-label': 'Move ' + name + ' up', disabled: i === 0, data: {f: f + ':up'}, on: {click: () => move(i)}}, '↑'),
    h('button', {type: 'button', 'aria-label': 'Move ' + name + ' down', disabled: i === n - 1, data: {f: f + ':down'}, on: {click: () => move(i + 2)}}, '↓'));
  const post = (path, body) => () => api('POST', path, body);
  const del = path => () => api('DELETE', path);
  const enc = encodeURIComponent;

  const num = n => Number(n || 0).toLocaleString();

  // icon draws one of the shapes in admin-help.js.
  function icon(name) {
    const NS = 'http://www.w3.org/2000/svg';
    const svg = document.createElementNS(NS, 'svg'), path = document.createElementNS(NS, 'path');
    svg.setAttribute('viewBox', '0 0 24 24'); svg.setAttribute('class', 'ic'); svg.setAttribute('aria-hidden', 'true'); svg.setAttribute('focusable', 'false');
    path.setAttribute('d', SETUP.icons[name]);
    svg.append(path);
    return svg;
  }

  // ---- help, only when asked for ----

  let helpFrom = null;   // the button that opened the panel, to go back to
  // helpButton is the (i) beside something. parts are [heading, words] pairs.
  const helpButton = (title, parts, f) => h('button', {type: 'button', class: 'help', 'aria-label': 'Help with ' + title, 'aria-expanded': 'false', 'aria-controls': 'drawer', data: {f: 'help:' + f},
    on: {click: e => openHelp(e.currentTarget, title, parts)}}, icon('info'));
  function openHelp(from, title, parts) {
    closeHelp();
    helpFrom = from; from.setAttribute('aria-expanded', 'true');
    $('helpTitle').textContent = title;
    fill($('helpBody'), parts.filter(([, words]) => words).map(([head, words]) => h('section', null, h('h3', null, head), h('p', null, words))));
    $('drawer').classList.add('open');
    $('helpClose').focus();
  }
  function closeHelp(back) {
    if (!$('drawer').classList.contains('open')) return;
    $('drawer').classList.remove('open');
    if (helpFrom) { helpFrom.setAttribute('aria-expanded', 'false'); if (back && helpFrom.isConnected) helpFrom.focus(); }
    helpFrom = null;
  }
  $('helpClose').addEventListener('click', () => closeHelp(true));
  window.addEventListener('keydown', e => { if (e.key === 'Escape') closeHelp(true); });

  // ---- a list on the left, one thing's details on the right ----

  // On a narrow screen the details are below the list, so picking something scrolls to them.
  function show(set) {
    set(); closeHelp(); draw();
    const detail = $('detail');
    if (detail && window.matchMedia('(max-width: 1000px)').matches) detail.scrollIntoView({block: 'start'});
  }
  const rowButton = (on, f, click, ...kids) => h('button', {type: 'button', class: 'row2', 'aria-pressed': String(on), data: {f}, on: {click: () => show(click)}}, kids);
  const block = (...kids) => h('div', {class: 'block'}, kids);
  const head = (title, lead) => h('div', {class: 'screenhead'}, h('h2', null, title), h('p', null, lead));

  // ---- fields ----

  function accessPick(f, path) {
    return h('div', {class: 'seg', role: 'group', 'aria-label': 'What agents may do with ' + f.label},
      [['none', 'Hidden'], ['read', 'Can read'], ['write', 'Can change']].map(([v, word]) => h('button', {type: 'button', 'aria-pressed': String(f.agent_access === v), data: {f: 'f:' + f.key + ':a:' + v},
        on: {click: () => { if (f.agent_access !== v) act(post(path, {agent_access: v})); }}}, icon(v), h('span', null, word))));
  }
  const ACCESS_HELP = [['What it does', 'Says what a connected agent can see of this field, and whether it may change it.'],
    ...ACCESS.map(([, words], i) => [['Hidden', 'Can read', 'Can change'][i], words + '.']),
    ['Good to know', 'This holds for agents on this computer and for web chat apps. Every change an agent makes is listed under Agents, with Undo.']];

  function fieldList(all) {
    const count = v => all.filter(f => f.active && f.agent_access === v).length;
    const row = f => rowButton(f.key === fieldSel, 'fl:' + f.key, () => { fieldSel = f.key; },
      h('span', {class: 'rowname'}, f.label), !f.active && h('span', {class: 'tag2'}, 'Off'),
      h('span', {class: 'who', title: (ACCESS.find(([v]) => v === f.agent_access) || ['', ''])[1]}, icon(f.agent_access), h('span', {class: 'sr'}, (ACCESS.find(([v]) => v === f.agent_access) || ['', ''])[1])));
    const known = SETUP.fieldGroups.flatMap(([, keys]) => keys);
    const groups = [['Yours', all.filter(f => !f.system)],
      ...SETUP.fieldGroups.map(([name, keys]) => [name, keys.map(k => all.find(f => f.key === k && f.system)).filter(Boolean)]),
      ['Other', all.filter(f => f.system && !known.includes(f.key))]];
    return h('div', {class: 'card2 listcol'},
      h('button', {type: 'button', class: 'primary', 'aria-pressed': String(fieldSel === ADD), data: {f: 'fl:add'}, on: {click: () => show(() => { fieldSel = ADD; })}}, '+ Add a field'),
      h('p', {class: 'key'}, 'Agents:', h('span', null, icon('write'), count('write') + ' can change'), h('span', null, icon('read'), count('read') + ' can read'), h('span', null, icon('none'), count('none') + ' hidden')),
      groups.filter(([name, fs]) => fs.length || name === 'Yours').map(([name, fs]) => [h('h3', null, name), fs.length ? fs.map(row) : h('p', {class: 'effect pad'}, 'None yet.')]));
  }

  function fieldDetail(f, mine) {
    const path = '/api/admin/fields/' + enc(f.key);
    const n = (boot.usage.fields || {})[f.key] || 0, inViews = (boot.usage.field_views || {})[f.key] || [];
    const i = mine.findIndex(m => m.key === f.key);
    const canSearch = ['text', 'long_text', 'list', 'email_list', 'link_list'].includes(f.type);
    const blocked = n > 0 ? num(n) + many(n, ' person has', ' people have') + ' something in it. Switch it off instead: that hides it and keeps what was written.'
      : inViews.length ? 'The view "' + inViews[0] + '" uses it.' : '';
    return h('div', {class: 'card2', id: 'detail'},
      block(h('label', {class: 'lab'}, 'Name', text(f.label, 'Name of the field', v => act(post(path, {label: v})), {f: 'f:' + f.key + ':label'})),
        h('p', {class: 'effect'}, kindLabel(f), f.vocab_key && ' from "' + listOf(f.vocab_key).label + '"', '. ', f.layer === 'mine' ? 'Your own mark. ' : 'About the person. ',
          f.system ? 'Built into rolly.' : 'You added it.', !f.system && (n ? ' ' + num(n) + many(n, ' person has', ' people have') + ' something here.' : ' Nobody has anything here yet.'), !f.active && ' Switched off.')),
      block(h('div', {class: 'labrow'}, h('span', {class: 'lab'}, 'What may agents do with it?'), helpButton('Agent access', ACCESS_HELP, 'access')), accessPick(f, path)),
      f.system ? block(h('p', {class: 'aside'}, 'rolly relies on this field. You can rename it and choose what agents may do. Where it appears is fixed.'))
        : [block(h('span', {class: 'lab'}, 'Where it appears'),
          check('On each person\u2019s card', f.on_card, v => act(post(path, {on_card: v})), {f: 'f:' + f.key + ':card'}),
          check('As a column in the Excel file', f.exported, v => act(post(path, {exported: v})), {f: 'f:' + f.key + ':xl'}),
          canSearch && check('Search looks here', f.searchable, v => act(post(path, {searchable: v})), {f: 'f:' + f.key + ':s'})),
        mine.length > 1 && block(h('div', {class: 'labrow'}, h('span', {class: 'lab'}, 'Order'), mover(i, mine.length, p => act(post(path, {position: p})), f.label, 'f:' + f.key), h('span', {class: 'effect'}, (i + 1) + ' of ' + mine.length + ' of your fields'))),
        block(h('div', {class: 'line wrapline'},
          h('button', {type: 'button', data: {f: 'f:' + f.key + ':on'}, on: {click: () => act(post(path, {active: !f.active}), f.active ? 'Switched off. What was written is kept.' : 'Switched on.')}}, f.active ? 'Switch off' : 'Switch on'),
          h('button', {type: 'button', class: 'danger', disabled: !!blocked, on: {click: () => { if (confirm('Delete the field "' + f.label + '"? Nobody has anything in it.')) act(del(path), 'Deleted.'); }}}, 'Delete')),
          blocked && h('p', {class: 'effect'}, 'Cannot be deleted: ' + blocked))]);
  }

  function addFieldForm() {
    const draftKind = h('select', {id: 'nfKind'}, boot.field_types.map(t => h('option', {value: t.key}, t.label)));
    const hint = h('p', {class: 'effect', id: 'nfHint'}, boot.field_types[0].hint);
    const pickList = lists().filter(l => l.key !== 'evidence_level').sort((a, b) => a.system - b.system);  // the owner's own lists first
    const draftList = h('label', {class: 'lab', id: 'nfListWrap', hidden: true}, 'Picks from', h('select', {id: 'nfList'}, pickList.map(l => h('option', {value: l.key}, l.label + (l.system ? '' : ' (yours)')))));
    draftKind.addEventListener('change', () => {
      const t = boot.field_types.find(t => t.key === draftKind.value);
      hint.textContent = t ? t.hint : '';
      draftList.hidden = !['choice', 'multi_choice'].includes(draftKind.value);
    });
    return h('form', {class: 'card2', id: 'detail', on: {submit: async e => {
      e.preventDefault();
      const kind = draftKind.value;
      const body = {label: $('nfName').value, type: kind, layer: $('nfLayer').value};
      if (['choice', 'multi_choice'].includes(kind)) body.list = $('nfList').value;
      const before = new Set(fields().map(f => f.key));
      if (await act(post('/api/admin/fields', body), 'Added. It is on the card, in the views and in the Excel file now.')) {
        const made = fields().find(f => !before.has(f.key));
        if (made) { fieldSel = made.key; draw(); }
      }
    }}},
      block(h('h3', null, 'Add a field'), h('p', {class: 'effect'}, 'Anything you want to keep about people that rolly does not have.')),
      block(h('label', {class: 'lab'}, 'Name', h('input', {type: 'text', id: 'nfName', required: true, maxlength: 80, placeholder: 'Birthday'})),
        h('label', {class: 'lab'}, 'Kind', draftKind), hint, draftList,
        h('label', {class: 'lab'}, 'Whose', h('select', {id: 'nfLayer'},
          h('option', {value: 'mine'}, 'Your own mark: set straight on the card'),
          h('option', {value: 'record'}, 'About the person: changed with Edit, like their company'))),
        h('p', {class: 'aside'}, 'Kind and whose cannot be changed later, because what people hold depends on them. Need a new list to pick from? Make it under Lists first.'),
        h('div', null, h('button', {type: 'submit', class: 'primary'}, 'Add field'))));
  }

  function fieldsPane() {
    const all = fields(), mine = all.filter(f => !f.system);
    if (fieldSel !== ADD && !fieldOf(fieldSel)) fieldSel = all[0].key;
    return [head('Fields', 'Each field is one thing you keep about a person. Pick one to change it.'),
      h('div', {class: 'twocol'}, fieldList(all), fieldSel === ADD ? addFieldForm() : fieldDetail(fieldOf(fieldSel), mine))];
  }

  // ---- lists ----

  function listsPane() {
    const all = lists();
    if (!boot.meta.vocabs[listKey]) listKey = all[0].key;
    const list = listOf(listKey), rules = boot.rules[listKey] || {flags: []}, choices = opts(listKey);
    const base = '/api/admin/lists/' + enc(listKey), path = o => base + '/choices/' + enc(o.key);
    const usedBy = (boot.usage.list_fields || {})[listKey] || [];
    const flagCell = (o, fl) => {
      const on = !!(o.meaning && o.meaning[fl.name]);
      if (fl.pick) return h('td', null, pick('', (o.meaning && o.meaning[fl.name]) || '', [['', 'Nothing'], ...opts(fl.pick).map(c => [c.key, c.label])],
        v => act(post(path(o), {flags: {[fl.name]: v}})), {aria: fl.label + ' for ' + o.label, f: 'o:' + o.key + ':' + fl.name}));
      if (fl.one) return h('td', {class: 'mid'}, h('input', {type: 'radio', name: 'flag-' + fl.name, checked: on, 'aria-label': fl.label + ': ' + o.label,
        data: {f: 'o:' + o.key + ':' + fl.name}, on: {change: () => act(post(path(o), {flags: {[fl.name]: true}}))}}));
      return h('td', {class: 'mid'}, h('input', {type: 'checkbox', checked: on, 'aria-label': fl.label + ': ' + o.label,
        data: {f: 'o:' + o.key + ':' + fl.name}, on: {change: e => act(post(path(o), {flags: {[fl.name]: e.target.checked}}))}}));
    };
    const row = (o, i) => {
      const n = used(listKey, o.key);
      // A choice with a job only one choice can hold cannot be deleted, and "not rated" stays first.
      const m = o.meaning || {}, first = choices[0] && choices[0].meaning && choices[0].meaning.unrated;
      const job = m.unrated || m.default || (rules.flags || []).some(fl => fl.one && m[fl.name]);
      const why = n > 0 ? 'In use. Untick "Offered" instead.' : job ? 'This choice has a job only one choice can hold.' : '';
      const fixed = first && i === 0, lo = first ? 1 : 0;
      const count = listKey === 'interaction_type' ? num(n) + many(n, ' entry', ' entries') : num(n) + many(n, ' person', ' people');
      return h('tr', {class: o.active ? '' : 'off'},
        h('td', null, text(o.label, 'Name of the choice', v => act(post(path(o), {label: v})), {f: 'o:' + o.key + ':label'})),
        rules.short && h('td', null, text(o.short_label, 'Short label for ' + o.label, v => act(post(path(o), {short: v})), {class: 'short', f: 'o:' + o.key + ':short', placeholder: 'Same'})),
        (rules.flags || []).map(fl => flagCell(o, fl)),
        h('td', {class: 'note nowrap'}, n ? count : 'Not used'),
        rules.switch && h('td', {class: 'mid'}, h('input', {type: 'checkbox', checked: o.active, 'aria-label': 'Offer ' + o.label, data: {f: 'o:' + o.key + ':on'},
          on: {change: e => act(post(path(o), {active: e.target.checked}), e.target.checked ? 'Offered again.' : 'No longer offered. People who have it keep it.')}})),
        rules.reorder && h('td', null, fixed ? h('span', {class: 'note'}, 'Stays first') : mover(i - lo, choices.length - lo, p => act(post(path(o), {position: p + lo})), o.label, 'o:' + o.key)),
        rules.add && h('td', null, h('button', {type: 'button', class: 'danger', disabled: !!why, title: why,
          'aria-label': 'Delete ' + o.label, on: {click: () => { if (confirm('Delete the choice "' + o.label + '"? Nobody uses it.')) act(del(path(o)), 'Deleted.'); }}}, 'Delete')));
    };
    const columns = [...(rules.flags || []).map(fl => [fl.label, fl.hint]),
      rules.switch && ['Offered', 'Untick to stop offering a choice. People who already have it keep it.'],
      ['Used by', 'How many have this choice now. A choice in use cannot be deleted.']].filter(Boolean);
    return [head('Lists', 'The choices your fields offer. Pick a list to change it.'), h('div', {class: 'split'},
      h('div', {class: 'card2 listcol'},
        h('div', {class: 'sidelist'}, all.map(l => h('button', {type: 'button', class: 'sideitem', 'aria-pressed': String(l.key === listKey), data: {f: 'l:' + l.key},
          on: {click: () => show(() => { listKey = l.key; })}}, h('b', null, l.label), h('span', {class: 'note'}, (l.options || []).length + many((l.options || []).length, ' choice', ' choices') + (l.system ? '' : ' · yours'))))),
        h('form', {class: 'addform', on: {submit: async e => {
          e.preventDefault();
          let made = null;
          await act(async () => { made = await json('POST', '/api/admin/lists', {label: $('nlName').value}); listKey = made.key; }, 'List added. Give it some choices, then use it in a field.');
        }}}, h('h3', null, 'New list'),
          h('label', {class: 'pk'}, h('span', null, 'Name'), h('input', {type: 'text', id: 'nlName', required: true, maxlength: 80, placeholder: 'Tier'})),
          h('button', {type: 'submit'}, 'Add list'))),
      h('section', {class: 'panel', id: 'detail'},
        h('div', {class: 'line'}, text(list.label, 'Name of the list', v => act(post(base, {label: v})), {class: 'grow title', f: 'l:name'}), helpButton('This list', columns, 'list')),
        h('p', {class: 'note'}, list.system ? 'One of rolly\u2019s own lists.' : 'A list you made.', ' ',
          usedBy.length ? 'Used by: ' + usedBy.join(', ') + '.' : 'No field uses it yet. Add one under Fields.'),
        rules.note && h('p', {class: 'sub'}, rules.note),
        choices.length ? h('div', {class: 'tablewrap'}, h('table', null,
          h('thead', null, h('tr', null, h('th', null, 'Choice'), rules.short && h('th', null, 'Short label'), (rules.flags || []).map(fl => h('th', {title: fl.hint}, fl.label)),
            h('th', null, 'Used by'), rules.switch && h('th', null, 'Offered'), rules.reorder && h('th', null, 'Order'), rules.add && h('th', null, ''))),
          h('tbody', null, choices.map(row)))) : h('p', {class: 'empty'}, 'No choices yet.'),
        rules.add && h('form', {class: 'addform', on: {submit: async e => {
          e.preventDefault();
          if (await act(post(base + '/choices', {label: $('ncName').value}), 'Choice added.')) { const el = $('ncName'); if (el) el.focus(); }
        }}}, h('div', {class: 'line wrapline'},
          h('label', {class: 'pk grow'}, h('span', null, 'Add a choice'), h('input', {type: 'text', id: 'ncName', required: true, maxlength: 80})),
          h('button', {type: 'submit', class: 'primary'}, 'Add choice'))),
        !list.system && h('div', {class: 'line wrapline'},
          h('button', {type: 'button', class: 'danger', disabled: usedBy.length > 0, title: usedBy.length ? 'A field uses this list.' : '',
            on: {click: () => { if (confirm('Delete the list "' + list.label + '"?')) act(del(base), 'List deleted.'); }}}, 'Delete this list'),
          usedBy.length > 0 && h('span', {class: 'note'}, 'It can be deleted once no field uses it.'))))];
  }

  // ---- views ----

  // What a condition can test: any field, or one of rolly's ready-made tests.
  const TESTS = [['known', 'Is known to me'], ['has_interaction', 'Has interaction notes'], ['invite_ready', 'Is ready for the newsletter invite'], ['marked', 'Is marked by me'], ['edited', 'Is edited or added by me'], ['enriched', 'Has facts from Hunter']];
  function whats() {
    const out = [];
    for (const f of fields()) if (boot.ops[f.type] && boot.ops[f.type].length) out.push(['f:' + f.key, f.label + (f.active ? '' : ' (switched off)')]);
    for (const [k, l] of TESTS) out.push(['t:' + k, l]);
    for (const [list, kind, word] of [['status', 's', 'Status'], ['closeness', 'c', 'Closeness']])
      for (const fl of ((boot.rules[list] || {}).flags || [])) if (!fl.one || fl.name === 'invited') out.push([kind + ':' + fl.name, word + ': ' + fl.label.toLowerCase()]);
    return out;
  }
  const blankRow = () => ({what: 'f:' + fields()[0].key, op: '', value: ''});
  function toFilter(row) {
    const [kind, key] = [row.what.slice(0, 1), row.what.slice(2)];
    if (kind === 't') return {test: key};
    if (kind === 's') return {test: 'status_flag', flag: key};
    if (kind === 'c') return {test: 'closeness_flag', flag: key};
    const f = fieldOf(key) || {type: 'text'}, ops = boot.ops[f.type] || [];
    const op = ops.find(o => o.key === row.op) || ops[0] || {key: 'set'};
    const out = {test: 'field', field: key, op: op.key};
    if (op.needs_value) out.value = f.type === 'bool' ? (row.value === 'false' ? 'false' : 'true') : String(row.value || '').trim();
    return out;
  }
  function fromFilter(f) {
    if (f.test === 'all_of') return (f.of || []).map(fromFilter).flat();
    if (f.test === 'field') return [{what: 'f:' + f.field, op: f.op, value: f.value || ''}];
    if (f.test === 'status_flag') return [{what: 's:' + f.flag, op: '', value: ''}];
    if (f.test === 'closeness_flag') return [{what: 'c:' + f.flag, op: '', value: ''}];
    return [{what: 't:' + f.test, op: '', value: ''}];
  }
  const OWN = {all: 'Everyone', hidden: 'People you have hidden', duplicates: 'Possible duplicates, side by side', evidence_level: 'People at one evidence level'};
  function inWords(f) {
    if (f.test === 'all_of') return (f.of || []).map(inWords).join(', and ');
    if (f.test === 'field') {
      const fd = fieldOf(f.field) || {label: f.field, type: 'text'};
      const op = (boot.ops[fd.type] || []).find(o => o.key === f.op) || {label: f.op};
      let value = f.value || '';
      if (fd.vocab_key && value) value = optLabel(fd.vocab_key, value);
      if (fd.type === 'bool') return fd.label + (f.value === 'true' ? ' is yes' : ' is no');
      return fd.label + ' ' + op.label + (op.needs_value ? ' ' + value : '');
    }
    if (f.test === 'evidence_level') return 'Evidence level is ' + optLabel('evidence_level', f.key);
    const w = whats().find(([k]) => k === (f.test === 'status_flag' ? 's:' + f.flag : f.test === 'closeness_flag' ? 'c:' + f.flag : 't:' + f.test));
    return w ? w[1] : (OWN[f.test] || f.test);
  }

  function conditionRow(row, i, rows, touch) {
    const kind = row.what.slice(0, 1), f = kind === 'f' ? fieldOf(row.what.slice(2)) : null;
    const ops = f ? (boot.ops[f.type] || []) : [];
    if (f && !ops.find(o => o.key === row.op)) row.op = ops[0] ? ops[0].key : '';
    const op = ops.find(o => o.key === row.op);
    let value = null;
    if (f && op && op.needs_value) {
      const set = e => { row.value = e.target.value; touch(); };
      if (f.type === 'bool') { if (row.value !== 'false') row.value = 'true'; value = h('select', {'aria-label': 'Value', value: row.value, data: {f: 'c:' + i + ':value'}, on: {change: set}}, h('option', {value: 'true'}, 'yes'), h('option', {value: 'false'}, 'no')); }
      else if (f.vocab_key) { const cs = opts(f.vocab_key); if (!cs.find(c => c.key === row.value)) row.value = cs[0] ? cs[0].key : ''; value = h('select', {'aria-label': 'Value', value: row.value, data: {f: 'c:' + i + ':value'}, on: {change: set}}, cs.map(c => h('option', {value: c.key}, c.label + (c.active ? '' : ' (not offered)')))); }
      else value = h('input', {type: f.type === 'date' ? 'date' : f.type === 'number' ? 'number' : 'text', step: f.type === 'number' ? 'any' : null, 'aria-label': 'Value', value: row.value, required: true, class: 'grow', data: {f: 'c:' + i + ':value'}, on: {input: set}});
    }
    return h('div', {class: 'line wrapline cond'},
      h('span', {class: 'note joiner'}, i === 0 ? 'People where' : 'and'),
      h('select', {'aria-label': 'What to test', value: row.what, data: {f: 'c:' + i + ':what'}, on: {change: e => { row.what = e.target.value; row.op = ''; row.value = ''; touch(); draw(); }}}, whats().map(([v, l]) => h('option', {value: v}, l))),
      f && ops.length > 1 && h('select', {'aria-label': 'Comparison', value: row.op, data: {f: 'c:' + i + ':op'}, on: {change: e => { row.op = e.target.value; touch(); draw(); }}}, ops.map(o => h('option', {value: o.key}, o.label))),
      f && ops.length === 1 && h('span', {class: 'note'}, ops[0].label),
      value,
      rows.length > 1 && h('button', {type: 'button', 'aria-label': 'Remove this condition', on: {click: () => { rows.splice(i, 1); touch(); draw(); }}}, 'Remove'));
  }

  const VIEW_HELP = [['What it is', 'A view is a saved filter: a line in the filter menu of the rolodex.'],
    ['rolly\u2019s own views', 'They can be renamed, moved or taken off the menu, but what they show is fixed.'],
    ['Your views', 'Built from conditions. A person shows only if every condition is true.']];
  const filterOf = v => { try { return typeof v.filter === 'string' ? JSON.parse(v.filter) : v.filter; } catch { return {test: 'all'}; } };
  const dirtyViews = () => Object.values(viewDrafts).some(d => d.dirty);

  // The form for a view of the owner's own: a new one, or one being changed.
  function viewForm(key, v) {
    const d = viewDrafts[key] || (viewDrafts[key] = {label: v ? v.label : '', rows: v ? fromFilter(filterOf(v)) : [blankRow()], dirty: false});
    const bar = h('div', {class: 'line wrapline'});
    const buttons = () => fill(bar,
      h('button', {type: 'submit', class: 'primary'}, v ? 'Save view' : 'Add view'),
      d.dirty && h('button', {type: 'button', on: {click: () => { delete viewDrafts[key]; draw(); }}}, 'Discard changes'),
      d.dirty && h('span', {class: 'unsaved'}, 'Not saved yet'));
    const touch = () => { if (!d.dirty) { d.dirty = true; buttons(); } };
    buttons();
    return h('form', {class: 'block', on: {submit: async e => {
      e.preventDefault();
      const filters = d.rows.map(toFilter);
      const body = {label: d.label, filter: filters.length === 1 ? filters[0] : {test: 'all_of', of: filters}};
      const before = new Set(views().map(x => x.key));
      if (await act(post(v ? '/api/admin/views/' + enc(v.key) : '/api/admin/views', body), v ? 'View saved.' : 'View added. It is in the rolodex\u2019s filter menu now.')) {
        delete viewDrafts[key];
        const made = views().find(x => !before.has(x.key));
        if (!v && made) viewSel = made.key;
        draw();
      }
    }}},
      h('label', {class: 'lab'}, 'Name', h('input', {type: 'text', id: 'vdName', required: true, maxlength: 80, value: d.label, placeholder: 'Gold tier with a birthday', on: {input: e => { d.label = e.target.value; touch(); }}})),
      d.rows.map((r, i) => conditionRow(r, i, d.rows, touch)),
      h('div', null, d.rows.length < boot.max_conditions && h('button', {type: 'button', data: {f: 'c:add'}, on: {click: () => { d.rows.push(blankRow()); d.dirty = true; draw(); }}}, '+ Add a condition')),
      bar);
  }

  function viewDetail(v, all) {
    if (!v) return h('div', {class: 'card2', id: 'detail'}, block(h('h3', null, 'Add a view')), viewForm(ADD, null));
    const path = '/api/admin/views/' + enc(v.key), i = all.findIndex(x => x.key === v.key);
    return h('div', {class: 'card2', id: 'detail'},
      v.system ? [block(h('label', {class: 'lab'}, 'Name', text(v.label, 'Name of the view', l => act(post(path, {label: l})), {f: 'v:' + v.key + ':label'}))),
        block(h('div', {class: 'labrow'}, h('span', {class: 'lab'}, 'What it shows'), helpButton('Views', VIEW_HELP, 'view')), h('p', {class: 'shows'}, inWords(filterOf(v))), h('p', {class: 'effect'}, 'One of rolly\u2019s own, so this is fixed.'))]
        : viewForm(v.key, v),
      block(check('Show it on the filter menu', v.active, on => act(post(path, {active: on}), on ? 'Back on the menu.' : 'Taken off the menu.'), {f: 'v:' + v.key + ':on'}),
        h('div', {class: 'labrow'}, h('span', {class: 'lab'}, 'Place on the menu'), mover(i, all.length, p => act(post(path, {position: p})), v.label, 'v:' + v.key), h('span', {class: 'effect'}, (i + 1) + ' of ' + all.length))),
      !v.system && block(h('div', null, h('button', {type: 'button', class: 'danger', on: {click: () => { if (confirm('Delete the view "' + v.label + '"?')) { delete viewDrafts[v.key]; act(del(path), 'Deleted.'); } }}}, 'Delete this view'))));
  }

  function viewsPane() {
    const all = views();
    if (viewSel !== ADD && !all.some(v => v.key === viewSel)) viewSel = all[0] ? all[0].key : ADD;
    const list = h('div', {class: 'card2 listcol'},
      h('button', {type: 'button', class: 'primary', 'aria-pressed': String(viewSel === ADD), data: {f: 'vl:add'}, on: {click: () => show(() => { viewSel = ADD; })}}, '+ Add a view'),
      h('h3', null, 'In menu order'),
      all.map(v => rowButton(v.key === viewSel, 'vl:' + v.key, () => { viewSel = v.key; },
        h('span', {class: 'rowname' + (v.active ? '' : ' dim')}, v.label),
        viewDrafts[v.key] && viewDrafts[v.key].dirty && h('span', {class: 'unsaved'}, 'Not saved'),
        !v.system && h('span', {class: 'tag2'}, 'Yours'), !v.active && h('span', {class: 'tag2'}, 'Off'))));
    return [head('Views', 'Saved filters for the rolodex\u2019s filter menu, in this order.'),
      h('div', {class: 'twocol'}, list, viewDetail(all.find(v => v.key === viewSel), all))];
  }

  // ---- settings ----

  const info = key => boot.settings.find(s => s.key === key);
  const valueOf = key => key in drafts ? drafts[key] : (boot.meta.settings[key] || '');
  const keysOn = screen => {
    const named = Object.values(SETUP.screens).flatMap(s => s.groups.flat());
    const groups = SETUP.screens[screen].groups.map(g => g.filter(info));
    if (screen === TABS[0]) groups.push(boot.settings.map(s => s.key).filter(k => !named.includes(k)));
    return groups.filter(g => g.length);
  };
  const changedOn = screen => keysOn(screen).flat().filter(k => k in drafts);

  // The invite as one made-up person would get it, filled in the way internal/core/card.go does it.
  function preview() {
    const parts = {first_name: 'Cara', where: 'Example Guild', hint: ', e.g. about: her new garden', owner_name: valueOf('owner_name'),
      newsletter_name: valueOf('newsletter_name'), signup_url: valueOf('signup_url').trim() || '[your sign-up link]'};
    return valueOf('invite_template').replace(/\{(\w+)\}/g, (all, k) => Object.prototype.hasOwnProperty.call(parts, k) ? parts[k] : all);
  }

  // ---- picking the meaning-search model ----

  const TYPE = '\u0000type';
  const bytes = n => n >= 1e9 ? (n / 1e9).toFixed(1) + ' GB' : Math.max(1, Math.round(n / 1e6)) + ' MB';
  const modelOf = name => ((models && models.models) || []).find(m => m.name === name || m.name === name + ':latest');

  async function askForModels() {
    const asked = models = {asking: true, models: []};
    let answer;
    try { answer = await json('GET', '/api/admin/models'); }
    catch (err) { if (err instanceof SignedOut) return; answer = {models: [], problem: err.message}; }
    if (models !== asked) return;   // the set-up was read again meanwhile
    models = answer;
    if (tab === 'search') draw();
  }

  function modelFacts(name) {
    const m = name && modelOf(name);
    if (!m) return null;
    const facts = [
      ['Size on disk', m.size && bytes(m.size)],
      ['Detail kept', m.dimensions && num(m.dimensions) + ' numbers per person'],
      ['Longest text it reads', m.context && num(m.context) + ' tokens, about ' + num(Math.round(m.context * 0.75)) + ' words'],
      ['Family', m.family], ['Parameters', m.parameters], ['Compression', m.quant],
      ['Downloaded', m.modified], ['Licence', m.licence],
    ].filter(([, v]) => v);
    return [m.name.startsWith('nomic-embed-text') && h('p', {class: 'effect'}, h('span', {class: 'tag2'}, 'Tried with rolly')),
      facts.length ? h('dl', {class: 'facts'}, facts.map(([k, v]) => [h('dt', null, k), h('dd', null, v)])) : null];
  }

  // The model box: a list of what the server already has, with what it says about each one. The
  // box to type a name stays for a server that cannot be asked, or a model not downloaded yet.
  function modelControl(id, typed) {
    if (!models) askForModels();
    const value = valueOf('meaning_model');
    const box = () => h('input', {type: 'text', id: id + '-name', value, 'aria-label': 'Name of the model', on: {input: e => typed('meaning_model', e.target.value.trim())}});
    if (models.asking) return [h('select', {id, disabled: true}, h('option', null, 'Asking the model server\u2026'))];
    const have = models.models || [], found = modelOf(value);
    if (models.problem || !have.length) return [
      h('input', {type: 'text', id, value, on: {input: e => typed('meaning_model', e.target.value.trim())}}),
      h('p', {class: 'aside'}, models.problem || 'The model server has no model for meaning-based search yet. With Ollama, run "ollama pull nomic-embed-text" in a terminal. rolly never downloads one for you.'),
      h('div', null, h('button', {type: 'button', data: {f: 'models:again'}, on: {click: () => { models = null; draw(); }}}, 'Ask again'))];
    const chosen = typeModel ? TYPE : found ? found.name : value;
    const facts = h('div', {class: 'modelfacts', 'aria-live': 'polite'}, modelFacts(chosen));
    const select = h('select', {id, data: {f: 'models:pick'}, value: chosen, on: {change: e => {
      const v = e.target.value;
      typeModel = v === TYPE;
      if (typeModel) { draw(); const b = $(id + '-name'); if (b) b.focus(); return; }
      typed('meaning_model', v);
      draw();
    }}},
      h('option', {value: ''}, 'Off'),
      have.map(m => h('option', {value: m.name}, m.name + (m.size ? '  (' + bytes(m.size) + ')' : ''))),
      value && !found && h('option', {value}, value + ' (not on the model server)'),
      h('option', {value: TYPE}, 'Type a name\u2026'));
    return [select, typeModel && box(),
      !models.sorted && h('p', {class: 'aside'}, 'This server does not say what each model is for, so every model is listed. Pick one made for embeddings.'),
      facts];
  }

  function settingsPane(screen) {
    const spec = SETUP.screens[screen];
    const bar = h('div', {class: 'savebar'});
    const bubble = screen === 'invite' ? h('p', {class: 'bubble'}, preview()) : null;
    const refresh = () => {
      const n = changedOn(screen).length;
      bar.hidden = !n;
      fill(bar, h('span', null, n + many(n, ' change', ' changes') + ' not saved yet.'),
        h('button', {type: 'button', on: {click: () => { for (const k of changedOn(screen)) delete drafts[k]; draw(); }}}, 'Discard'),
        h('button', {type: 'submit', class: 'primary', data: {f: 'set:save'}}, 'Save changes'));
      if (bubble) bubble.textContent = preview();
      drawMenu();
    };
    const typed = (key, v) => { if (v === (boot.meta.settings[key] || '')) delete drafts[key]; else drafts[key] = v; refresh(); };
    const row = key => {
      const s = info(key), words = SETUP.settings[key] || {effect: s.hint}, id = 'set-' + key;
      const box = key === 'meaning_model' ? null : s.long || key === 'description'
        ? h('textarea', {id, rows: s.long ? 10 : 3, value: valueOf(key), on: {input: e => typed(key, e.target.value)}})
        : h('input', {type: 'text', id, value: valueOf(key), inputmode: ['list_page_size', 'cold_after_days'].includes(key) || info(key).default ? 'numeric' : null, on: {input: e => typed(key, e.target.value)}});
      const chips = s.long && h('div', {class: 'chips'}, SETUP.placeholders.map(([p, label]) => h('button', {type: 'button', title: '{' + p + '}', on: {click: () => {
        box.setRangeText('{' + p + '}', box.selectionStart, box.selectionEnd, 'end');
        typed(key, box.value); box.focus();
      }}}, label)));
      return block(h('div', {class: 'labrow'}, h('label', {class: 'lab', for: id}, s.label),
        helpButton(s.label, [['What it does', s.hint], ['Where you will notice it', words.where], ['Good to know', words.tip]], key)),
        box || modelControl(id, typed), h('p', {class: 'effect'}, words.effect), chips);
    };
    const cards = keysOn(screen).map((g, i) => spec.advanced !== i ? h('div', {class: 'card2'}, g.map(row))
      : h('details', {class: 'card2 advanced', open: advancedOpen, on: {toggle: e => { advancedOpen = e.target.open; }}},
        h('summary', {data: {f: 'adv'}}, 'Advanced: retries and waiting'), g.map(row),
        block(h('div', null, h('button', {type: 'button', data: {f: 'adv:reset'}, on: {click: () => {
          for (const k of g) { if (info(k).default === (boot.meta.settings[k] || '')) delete drafts[k]; else drafts[k] = info(k).default; }
          draw();
        }}}, 'Reset to defaults')))));
    const form = h('form', {class: 'settings', on: {submit: async e => {
      e.preventDefault();
      const out = {};
      for (const k of changedOn(screen)) out[k] = drafts[k];
      if (await act(post('/api/admin/settings', {values: out}), 'Saved.')) { for (const k of Object.keys(out)) delete drafts[k]; draw(); }
    }}},
      bubble ? h('div', {class: 'twocol invite'}, h('div', {class: 'stack2'}, cards),
        h('aside', {class: 'preview'}, h('h3', null, 'What Cara would get'), bubble, h('p', {class: 'effect'}, 'Cara is made up. The part in [brackets] is for you to write before you send it.')))
        : h('div', {class: 'stack2 narrow'}, cards),
      screen === 'search' && h('p', {class: 'effect'}, 'When the model is saved, make the index on ', h('a', {href: '/patterns'}, 'the Patterns page'), ', under "Find by meaning".'),
      bar);
    refresh();
    return [head(spec.title, spec.lead), form];
  }

  // ---- Hunter ----

  const hunterOn = () => boot.meta.settings.hunter_on === '1';
  const link = (href, words) => h('a', {href, target: '_blank', rel: 'noreferrer'}, words);

  async function askHunterState() {
    const asked = hunterNow = {asking: true};
    let answer;
    try { answer = await json('GET', '/api/admin/hunter'); }
    catch (err) { if (err instanceof SignedOut) return; answer = {problem: err.message}; }
    if (hunterNow !== asked) return;
    hunterNow = answer;
    if (tab === 'hunter') draw();
  }

  // Ask Hunter about a key: the one typed, or the one rolly holds. Only a button does this.
  async function testKey(holder, key) {
    holder.answer = {asking: true};
    draw();
    try { holder.answer = await json('POST', '/api/admin/hunter/test', {key}); }
    catch (err) { if (err instanceof SignedOut) return; holder.answer = {problem: err.message}; }
    draw();
  }

  function answerLine(answer) {
    const a = answer && answer.account;
    return h('div', {role: 'status'},
      !answer ? null : answer.asking ? h('p', {class: 'effect'}, 'Asking Hunter\u2026')
        : a ? h('p', {class: 'aside'}, h('b', null, 'The key works. '), (a.plan || 'Your') + ' plan, ' + num(a.remaining) + ' of ' + num(a.available) + ' credits left' + (a.reset_date ? ', more on ' + a.reset_date : '') + '.')
          : h('p', {class: 'aside bad'}, answer.problem));
  }

  const keyBox = (holder, label) => h('label', {class: 'lab', for: 'hunterKey'}, label,
    h('input', {type: 'password', id: 'hunterKey', autocomplete: 'off', spellcheck: 'false', value: holder.key || '',
      on: {input: e => { holder.key = e.target.value.trim(); holder.answer = null; }}}));

  const keyFromEnv = () => h('p', {class: 'aside'}, 'rolly is using the key in the ', h('code', null, 'ROLLY_HUNTER_API_KEY'), ' setting of the terminal it was started from.');

  const HOW = 'To use it, press Fill gaps on the rolodex, or on a person\u2019s card. It shows you who before anything is sent. In your Hunter account, you can switch off saving found people to your leads.';

  async function finishWizard() {
    const w = wizard;
    const values = {hunter_max_credits: w.max, hunter_miss_days: w.days};
    if (await act(async () => {
      await api('POST', '/api/admin/settings', {values});
      await api('PUT', '/api/admin/hunter', {key: w.key || ''});
    }, 'Hunter is set up.')) { wizard = {step: 4}; draw(); }
  }

  function wizardView() {
    const w = wizard, names = ['What happens', 'Your key', 'Your limits'];
    const goTo = step => { w.step = step; draw(); const t = $('wizTitle'); if (t) t.focus(); };
    const title = words => h('h3', {id: 'wizTitle', tabindex: '-1'}, words);
    const back = step => h('button', {type: 'button', data: {f: 'wiz:back'}, on: {click: () => goTo(step)}}, 'Back');
    const next = (step, ok) => h('button', {type: 'button', class: 'primary', data: {f: 'wiz:next'}, disabled: !ok, on: {click: () => goTo(step)}}, 'Next');
    const steps = w.step < 4 && h('ol', {class: 'steps'}, names.map((n, i) => h('li', {'aria-current': w.step === i + 1 ? 'step' : null}, (i + 1) + '. ' + n)));
    let body;
    if (w.step === 1) {
      body = [title('What happens'),
        h('p', null, 'Hunter.io is a paid service, with a free allowance, that looks up facts about a person, such as their role or email.'),
        h('p', null, h('b', null, 'rolly sends'), ' an email or LinkedIn profile name, or a name with a company. ', h('b', null, 'It never sends'), ' your notes or history. Hidden people, staff and "Do not contact" are never looked up. "Find colleagues" sends a company\u2019s web address and your choices.'),
        h('p', null, h('b', null, 'What Hunter does with it: '), 'it logs requests and keeps the logs for 3 months, says it does not sell personal data for money, and uses outside companies to run its service. It does not say whether its own models learn from what you send.'),
        h('p', null, link('https://hunter.io/privacy-policy', 'Hunter\u2019s privacy policy'), ' \u00b7 ', link('https://github.com/agentic-incubator/rolly/blob/main/docs/hunter-data.md', 'rolly\u2019s summary, with sources')),
        h('div', {class: 'line'}, next(2, true))];
    } else if (w.step === 2) {
      const env = hunterNow.key === 'env';
      const works = w.answer && w.answer.account;
      body = [title('Your key'),
        h('p', null, 'A key is a long password that lets rolly use your Hunter account. ', link('https://hunter.io/api-keys', 'Get your key from Hunter'), ' (a free account will do).'),
        env ? keyFromEnv() : keyBox(w, hunterNow.key === 'file' ? 'Paste a new key, or leave empty to keep the one you have' : 'Paste your key'),
        h('div', null, h('button', {type: 'button', data: {f: 'wiz:test'}, on: {click: () => testKey(w, env ? '' : w.key || '')}}, 'Test the key')),
        answerLine(w.answer),
        h('p', {class: 'effect'}, 'The test costs nothing and sends nothing about anyone. The key is kept in a file of its own in your data folder. It is not encrypted, and backups leave it out.'),
        h('div', {class: 'line'}, back(1), next(3, works))];
    } else if (w.step === 3) {
      const box = (id, key, field) => h('label', {class: 'lab', for: id}, info(key).label,
        h('input', {type: 'text', inputmode: 'numeric', id, value: w[field], on: {input: e => { w[field] = e.target.value.trim(); }}}),
        h('span', {class: 'effect'}, info(key).hint));
      body = [title('Your limits'), box('wizMax', 'hunter_max_credits', 'max'), box('wizDays', 'hunter_miss_days', 'days'),
        h('div', {class: 'line'}, back(2), h('button', {type: 'button', class: 'primary', data: {f: 'wiz:on'}, on: {click: finishWizard}}, 'Turn on'))];
    } else {
      body = [title('Hunter is on'), h('p', null, HOW),
        h('div', {class: 'line'}, h('button', {type: 'button', class: 'primary', data: {f: 'wiz:done'}, on: {click: () => { wizard = null; draw(); }}}, 'Done'))];
    }
    return h('div', {class: 'card2 narrow'}, block(steps, ...body));
  }

  function hunterPane() {
    const spec = SETUP.screens.hunter;
    if (!hunterNow) askHunterState();
    if (hunterNow.asking) return [head(spec.title, spec.lead), h('p', {class: 'effect'}, 'Looking\u2026')];
    if (hunterNow.problem) return [head(spec.title, spec.lead), h('p', {class: 'aside bad'}, hunterNow.problem)];
    const startWizard = () => { wizard = {step: 1, max: valueOf('hunter_max_credits'), days: valueOf('hunter_miss_days')}; };
    if (!wizard && !hunterOn() && hunterNow.key === 'none') startWizard();
    if (wizard) return [head(spec.title, spec.lead), wizardView()];
    const env = hunterNow.key === 'env';
    const credits = hunterNow.credits || (hunterNow.credits = {});
    const replace = hunterNow.replace;
    const flip = on => on
      ? (hunterNow.key === 'none' ? (startWizard(), draw()) : act(() => api('PUT', '/api/admin/hunter', {}), 'Hunter is on.'))
      : act(post('/api/admin/settings', {values: {hunter_on: '0'}}), 'Hunter is off.');
    const status = h('div', {class: 'card2 narrow'},
      block(h('label', {class: 'ck switch'}, h('span', null, 'Fill gaps with Hunter'),
        h('input', {type: 'checkbox', role: 'switch', checked: hunterOn(), data: {f: 'hunter:on'}, on: {change: e => flip(e.target.checked)}}),
        h('b', {class: 'state'}, hunterOn() ? 'On' : 'Off')),
        h('p', {class: 'effect'}, HOW)),
      block(h('h3', null, 'Your key'),
        env ? keyFromEnv() : h('p', null, hunterNow.key === 'file' ? 'rolly has a key. It is never shown again.' : 'There is no key.'),
        !env && replace && [keyBox(replace, 'New key'),
          h('div', {class: 'line'},
            h('button', {type: 'button', class: 'primary', data: {f: 'hunter:keysave'}, on: {click: () => act(() => api('PUT', '/api/admin/hunter', {key: replace.key || ''}), 'Key replaced. Hunter is on.')}}, 'Save the key'),
            h('button', {type: 'button', on: {click: () => { hunterNow.replace = null; draw(); }}}, 'Cancel'))],
        h('div', {class: 'line wrapline'},
          hunterNow.key !== 'none' && h('button', {type: 'button', data: {f: 'hunter:credits'}, on: {click: () => testKey(credits, '')}}, 'Check credits'),
          !env && !replace && h('button', {type: 'button', data: {f: 'hunter:replace'}, on: {click: () => { hunterNow.replace = {}; draw(); $('hunterKey').focus(); }}}, 'Replace the key'),
          hunterNow.key === 'file' && h('button', {type: 'button', class: 'danger', data: {f: 'hunter:remove'}, on: {click: () => {
            if (confirm('Remove your Hunter key? Hunter will be switched off.')) act(del('/api/admin/hunter'), 'Key removed. Hunter is off.');
          }}}, 'Remove the key')),
        answerLine(credits.answer),
        h('p', null, link('https://github.com/agentic-incubator/rolly/blob/main/docs/hunter-data.md', 'What Hunter does with what you send'))));
    const form = settingsPane('hunter').slice(1);
    return [head(spec.title, spec.lead), status, form];
  }

  window.addEventListener('beforeunload', e => { if (Object.keys(drafts).length || dirtyViews()) { e.preventDefault(); e.returnValue = ''; } });

  // ---- agents ----

  const AGENT_TABS = [['local', 'On this computer'], ['web', 'Remote door'], ['changes', 'What changed']];
  const waitingCount = () => ((boot.remote && boot.remote.waiting) || []).length;
  const waitingWords = () => waitingCount() ? num(waitingCount()) + ' waiting' : '';

  // A row of tabs over one part of the screen. Arrow keys move between them.
  function tabStrip(label, items, current, choose, note) {
    const move = (e, i) => {
      const next = {ArrowLeft: i - 1, ArrowRight: i + 1, Home: 0, End: items.length - 1}[e.key];
      if (next === undefined) return;
      e.preventDefault();
      choose(items[(next + items.length) % items.length][0]);
    };
    return h('div', {class: 'subtabs', role: 'tablist', 'aria-label': label}, items.map(([key, words], i) =>
      h('button', {type: 'button', role: 'tab', id: 'sub-' + key, 'aria-selected': String(key === current), tabindex: key === current ? '0' : '-1',
        data: {f: 'sub:' + key}, on: {click: () => choose(key), keydown: e => move(e, i)}},
        words, h('span', {class: 'count', id: 'count-' + key}, note(key)))));
  }

  function agentsPane() {
    const tokens = boot.tokens || [];
    const copy = async () => {
      const box = $('secretBox');
      try { await navigator.clipboard.writeText(secret); flash('Copied.'); }
      catch { if (box) { box.focus(); box.select(); } flash('Select it and copy it by hand.', true); }
    };
    const choose = key => { agentTab = key; closeHelp(); draw(); const b = $('sub-' + key); if (b) b.focus(); };
    const local = () => [
      h('p', {class: 'sub'}, 'An agent is an AI helper that looks people up in your rolodex or logs what happened. Each one gets a token: a long secret that says who it is and what it may do. Make one token per agent, so the change history can tell them apart and you can switch one off without touching the others.'),
      h('div', {class: 'callout'},
        h('p', null, h('b', null, 'How an agent connects. '), 'It has to run on this computer, and it needs a token. There are two ways, and the agent\u2019s own settings say which it uses:'),
        h('p', null, 'It starts rolly itself. The command is ', h('code', null, boot.agent_command || 'rolly mcp'), ', with the token in a setting named ', h('code', null, 'ROLLY_TOKEN'), '.'),
        h('p', null, 'Or it connects to this address while rolly is open: ', h('code', null, location.origin + '/mcp'), ', sending the token as a bearer token.'),
        h('p', {class: 'note'}, 'The README has the steps for each agent. Agents that run on the web, not on this computer, connect through the remote door, on the next tab.')),
      secret && h('div', {class: 'secret', role: 'alert'},
        h('b', null, 'Copy this token now. rolly does not keep it and cannot show it again.'),
        h('div', {class: 'line'}, h('input', {type: 'text', id: 'secretBox', readonly: true, class: 'grow mono', value: secret, 'aria-label': 'The new token', on: {focus: e => e.target.select()}}),
          h('button', {type: 'button', class: 'primary', on: {click: copy}}, 'Copy')),
        h('p', {class: 'note'}, 'Paste it into the agent\u2019s own settings and nowhere else. Anyone who has it can do what the token allows.'),
        h('div', {class: 'line'}, h('button', {type: 'button', on: {click: () => { secret = null; draw(); }}}, 'I have copied it'))),
      h('form', {class: 'addform', on: {submit: async e => {
        e.preventDefault();
        await act(async () => { const made = await json('POST', '/api/admin/tokens', {name: $('tkName').value, scope: $('tkScope').value}); secret = made.secret; }, 'Token made.');
        const box = $('secretBox'); if (box) box.focus();
      }}}, h('h3', null, 'Make a token'),
        h('div', {class: 'line wrapline'},
          h('label', {class: 'pk grow'}, h('span', null, 'For which agent'), h('input', {type: 'text', id: 'tkName', required: true, maxlength: 60, placeholder: 'Desk assistant'})),
          h('label', {class: 'pk'}, h('span', null, 'It may'), h('select', {id: 'tkScope'}, h('option', {value: 'read'}, SCOPE.read), h('option', {value: 'write'}, SCOPE.write))),
          h('button', {type: 'submit', class: 'primary'}, 'Make token')),
        h('p', {class: 'note'}, 'Everyday changes are: log an interaction, add a note, set closeness, status and channels, add or correct a person. Each is recorded and can be undone. No token can merge, hide, import, export everything or open these set-up screens.')),
      tokens.length ? h('div', {class: 'tablewrap'}, h('table', null,
        h('thead', null, h('tr', null, h('th', null, 'Agent'), h('th', null, 'It may'), h('th', null, 'Made'), h('th', null, 'Last used'), h('th', null, ''))),
        h('tbody', null, tokens.map(t => h('tr', {class: t.revoked_at ? 'off' : ''},
          h('td', null, h('b', null, t.name)), h('td', {class: 'note'}, SCOPE[t.scope] || t.scope), h('td', {class: 'note nowrap'}, day(t.created_at)),
          h('td', {class: 'note nowrap'}, t.last_used_at ? day(t.last_used_at) : 'Never'),
          h('td', {class: 'nowrap'}, t.revoked_at ? h('span', {class: 'note'}, 'Revoked ' + day(t.revoked_at))
            : h('button', {type: 'button', class: 'danger', 'aria-label': 'Revoke the token for ' + t.name, on: {click: () => { if (confirm('Revoke the token for "' + t.name + '"? It stops working at once and cannot be switched back on.')) act(post('/api/admin/tokens/' + enc(t.id) + '/revoke'), 'Revoked. It no longer works.'); }}}, 'Revoke'))))))) : h('p', {class: 'empty'}, 'No tokens yet.'),
    ];
    const parts = {local, web: () => h('div', {id: 'doorBox', class: 'stack'}, doorBlock()), changes: activityBlock};
    return h('section', {class: 'panel'}, h('h2', null, 'Agents'),
      tabStrip('Parts of the Agents screen', AGENT_TABS, agentTab, choose, key => key === 'web' ? waitingWords() : ''),
      h('div', {class: 'subpane', role: 'tabpanel', 'aria-labelledby': 'sub-' + agentTab}, parts[agentTab]()));
  }

  // ---- the remote door ----

  // The remote door lets a chat app that runs on the web reach this rolodex, through a tunnel the
  // owner runs. This block is the owner's side of it: the switch, the sign-ins waiting for an
  // answer, and the connections already approved.
  function doorBlock() {
    const d = boot.remote || {on: false, address: '', waiting: [], connections: []};
    // typed() is what the owner has typed so far, read afresh each time. A copy taken when the
    // block was drawn goes stale as soon as they change a second thing, and Save would send that.
    const typed = () => doorDraft || {on: d.on, address: d.address};
    const draft = typed();
    // The switch only changes the door when Save is pressed. Until then it says so, because a
    // switch that reads Off while the door is still on is the dangerous way to be wrong.
    const switchWord = on => (on ? 'On' : 'Off') + (on !== d.on ? ', not saved yet' : '');
    const waiting = d.waiting || [], made = d.connections || [];
    const edit = change => { doorDraft = Object.assign({}, typed(), change); };
    let status;
    if (!d.on) status = h('p', null, h('b', null, 'The remote door is off. '), 'Nothing outside this computer can reach rolly.');
    else if (!d.listening) status = h('p', null, h('b', null, 'Switched on, but not open yet. '), 'It opens the next time rolly starts: stop rolly and start it again.');
    else status = [
      h('p', null, h('b', null, 'The remote door is open on this computer. '), 'It reaches the internet only while your tunnel is running.'),
      h('p', null, 'Point your tunnel at ', h('code', null, d.listening), ' and at nothing else. Never point a tunnel at the address in this browser\u2019s bar.'),
      h('p', null, 'To connect a chat app, press ', h('b', null, 'Connect an app'), ' below first. Then, in the app, add a connector with this address: ', h('code', null, d.link))];
    // Until the owner presses the button, the door takes no new app and starts no sign-in.
    const connect = !(d.on && d.listening) ? null : h('div', {class: 'line wrapline'}, d.taking_until
      ? [h('p', {class: 'grow'}, h('b', null, 'Ready for a new app until ' + moment(d.taking_until) + '. '), 'Go to the chat app now and connect it. Its page will show you a code to type here.'),
        h('button', {type: 'button', 'data-f': 'door:stop', on: {click: () => act(post('/api/admin/remote/connect', {open: false}), 'Stopped. No new app can connect.')}}, 'Stop')]
      : [h('p', {class: 'grow'}, h('b', null, 'No new app can connect right now. '), 'Apps you already approved keep working. To connect one, press the button, then go to the app within ten minutes.'),
        h('button', {type: 'button', class: 'primary', 'data-f': 'door:connect', on: {click: () => act(post('/api/admin/remote/connect', {open: true}), 'Ready. Go to the chat app and connect it within ten minutes.')}}, 'Connect an app')]);
    return [h('h3', null, 'Remote door'),
      h('p', {class: 'note'}, 'For chat apps that run on the web, such as Claude or ChatGPT. They cannot reach this computer by themselves. You run a tunnel, a program that gives this computer a public address, and rolly lets in only the apps you approve here. When such an app looks someone up, that person\u2019s details go to the app\u2019s company.'),
      h('div', {class: 'callout'}, status),
      connect,
      waiting.length ? h('div', {class: 'secret', role: 'alert'},
        h('b', null, waiting.length === 1 ? 'An app is asking to connect.' : waiting.length + ' requests to connect are waiting.'),
        h('p', null, 'If you pressed Connect in a chat app a moment ago, your browser is showing a page with a code. Type that code here to approve your own request.'),
        h('form', {class: 'line wrapline', on: {submit: e => {
          e.preventDefault();
          const sent = doorCode, may = doorMay;
          doorCode = ''; doorMay = 'read';
          act(post('/api/admin/remote/approve', {code: sent, scope: may}), 'Approved. Go back to your browser: it will carry on by itself.')
            .then(done => { if (!done) { doorCode = sent; doorMay = may; draw(); } });
        }}},
          h('label', {class: 'pk'}, h('span', null, 'Code from your browser'),
            h('input', {type: 'text', class: 'mono', id: 'doorCode', 'data-f': 'door:code', value: doorCode, maxlength: 12, size: 9, placeholder: 'ABC-DEF', autocomplete: 'off', autocapitalize: 'characters', spellcheck: 'false', required: true, on: {input: e => { doorCode = e.target.value; }}})),
          h('label', {class: 'pk'}, h('span', null, 'It may'),
            h('select', {'aria-label': 'What the app may do', 'data-f': 'door:may', on: {change: e => { doorMay = e.target.value; }}},
              ['read', 'write'].map(s => h('option', Object.assign({value: s}, doorMay === s ? {selected: true} : {}), SCOPE[s])))),
          h('button', {type: 'submit', class: 'primary'}, 'Approve')),
        h('p', {class: 'note'}, 'No code in your browser? Then a request here is not yours. Anyone who learns your public address can ask, from their own Claude or ChatGPT account. Asking gets them nothing: only the code approves, and only the browser that asked can see it. If a link or a message sent you to a page with a code, approve nothing.'),
        h('ul', {class: 'plain'}, waiting.map(w => h('li', {class: 'line wrapline'},
          h('span', null, 'Returns to ', h('b', null, w.site), '. Calls itself: ' + (w.app || '(no name given)') + ' (its own words). Ends at ' + moment(w.expires) + '.'),
          h('button', {type: 'button', class: 'danger', 'aria-label': 'Refuse the request that returns to ' + w.site + ' and ends at ' + moment(w.expires), on: {click: () => act(post('/api/admin/remote/requests/' + enc(w.id) + '/refuse'), 'Refused.')}}, 'Refuse'))))) : null,
      h('form', {class: 'addform', on: {submit: e => {
        e.preventDefault();
        const now = typed();
        const ending = made.some(c => !c.ended_at) && (!now.on || now.address.trim().replace(/\/+$/, '').toLowerCase() !== d.address);
        if (ending && !confirm('This ends every remote connection below, at once. Each app will have to connect again and be approved again. Go on?')) return;
        act(post('/api/admin/remote', {on: now.on, address: now.address}), now.on ? (d.listening ? 'Saved.' : 'Saved. Stop rolly and start it again to open the remote door.') : 'Saved. The remote door is off.');
      }}},
        h('div', {class: 'line wrapline'},
          h('label', {class: 'pk grow'}, h('span', null, 'Public address, from your tunnel'),
            h('input', {type: 'text', id: 'doorAddress', 'data-f': 'door:address', value: draft.address, maxlength: 300, placeholder: 'https://rolly.example.com', autocomplete: 'off', spellcheck: 'false', on: {input: e => edit({address: e.target.value})}})),
          h('label', {class: 'ck switch'}, h('span', null, 'Remote door'),
            h('input', Object.assign({type: 'checkbox', role: 'switch', id: 'doorOn', 'data-f': 'door:on', on: {change: e => { edit({on: e.target.checked}); e.target.nextSibling.textContent = switchWord(e.target.checked); }}}, draft.on ? {checked: true} : {})),
            h('b', {class: 'state', 'aria-live': 'polite'}, switchWord(draft.on))),
          h('button', {type: 'submit', class: 'primary'}, 'Save')),
        h('p', {class: 'note'}, 'Switching it off, or changing the address, ends every remote connection at once. rolly never starts a tunnel and never makes itself public: that is yours to do, and to stop.')),
      made.length ? h('div', {class: 'tablewrap'}, h('table', null,
        h('thead', null, h('tr', null, h('th', null, 'Connection'), h('th', null, 'It may'), h('th', null, 'Approved'), h('th', null, 'Last used'), h('th', null, ''))),
        h('tbody', null, made.map(c => h('tr', {class: c.ended_at ? 'off' : ''},
          h('td', null, h('b', null, c.name)), h('td', {class: 'note'}, SCOPE[c.scope] || c.scope), h('td', {class: 'note nowrap'}, day(c.created_at)),
          h('td', {class: 'note nowrap'}, c.last_used_at ? day(c.last_used_at) : 'Never'),
          h('td', null, c.ended_at ? h('span', {class: 'note'}, 'Ended ' + day(c.ended_at) + '. ' + (c.ended_why || ''))
            : h('button', {type: 'button', class: 'danger', 'aria-label': 'End the connection ' + c.name, on: {click: () => { if (confirm('End the connection "' + c.name + '"? It stops working at once. The app would have to connect again and be approved again.')) act(post('/api/admin/remote/connections/' + enc(c.id) + '/end'), 'Ended. It no longer works.'); }}}, 'End'))))))) : h('p', {class: 'empty'}, 'No remote connections yet.')];
  }

  // While the remote door is on and its screen is showing, ask every few seconds whether an app is
  // waiting. Only the door's own block is redrawn, so nothing typed elsewhere is lost.
  setInterval(async () => {
    if (!boot || busy || tab !== 'agents' || !(boot.remote && boot.remote.on) || document.visibilityState !== 'visible') return;
    let now;
    try { now = await json('GET', '/api/admin/remote'); } catch { return; }
    if (!boot || busy || tab !== 'agents' || JSON.stringify(now) === JSON.stringify(boot.remote)) return;
    boot.remote = now;
    const count = $('count-web');
    if (count) count.textContent = waitingWords();   // seen from the other tabs too
    const box = $('doorBox');
    if (!box) return;
    const active = document.activeElement, mark = active && active.dataset ? active.dataset.f : '';
    // Where the caret was, so a redraw in the middle of typing a code does not move it.
    let from = null, to = null;
    try { from = active.selectionStart; to = active.selectionEnd; } catch { from = null; }
    fill(box, doorBlock());
    const again = mark && [...box.querySelectorAll('[data-f]')].find(el => el.dataset.f === mark);
    if (again) {
      again.focus();
      if (typeof from === 'number' && typeof to === 'number') { try { again.setSelectionRange(from, to); } catch { /* not a text box */ } }
    }
  }, 3000);

  // What agents changed, newest first, each with a way to take it back.
  function activityBlock() {
    const first = boot.activity || {changes: [], more: false};
    const rows = first.changes.concat(older);
    const more = olderMore === null ? first.more : olderMore;
    const showOlder = async () => {
      if (busy || !rows.length) return;
      busy = true;
      try {
        const next = await json('GET', '/api/admin/activity?before=' + enc(rows[rows.length - 1].id));
        older = older.concat(next.changes); olderMore = next.more;
        draw();
      } catch (err) { if (!(err instanceof SignedOut)) flash(err.message, true); }
      finally { busy = false; }
    };
    return h('div', {class: 'stack', id: 'activity'}, h('h3', null, 'What agents changed'),
      h('p', {class: 'note'}, 'Every change an agent makes is listed here, newest first, under the name of its token. Undo puts things back as they were before that one change.'),
      rows.length ? h('div', {class: 'tablewrap'}, h('table', null,
        h('thead', null, h('tr', null, h('th', null, 'When'), h('th', null, 'Agent'), h('th', null, 'Person'), h('th', null, 'What it did'), h('th', null, ''))),
        h('tbody', null, rows.map(a => h('tr', {class: a.undone ? 'off' : ''},
          h('td', {class: 'note nowrap'}, moment(a.at)), h('td', null, a.token || 'An agent'),
          h('td', null, a.contact ? h('b', null, a.contact) : h('span', {class: 'note'}, 'No longer here')),
          h('td', null, a.what),
          h('td', {class: 'nowrap'}, a.undone ? h('span', {class: 'note'}, 'Undone')
            : a.can_undo ? h('button', {type: 'button', 'aria-label': 'Undo: ' + a.what + (a.contact ? ' (' + a.contact + ')' : ''), 'data-f': 'undo:' + a.id,
              on: {click: () => act(post('/api/undo', {change: a.id}), 'Undone.')}}, 'Undo') : '')))))) : h('p', {class: 'empty'}, 'No agent has changed anything yet.'),
      more && h('div', {class: 'line'}, h('button', {type: 'button', id: 'olderBtn', on: {click: showOlder}}, 'Show older')));
  }

  // ---- exporting and importing the settings file ----

  function filePane() {
    const download = async () => {
      try {
        const res = await api('GET', '/api/admin/setup');
        const name = ((res.headers.get('Content-Disposition') || '').match(/filename="?([^";]+)"?/) || [])[1] || 'rolly-setup.json';
        const url = URL.createObjectURL(await res.blob());
        const a = h('a', {href: url, download: name}); document.body.append(a); a.click(); a.remove();
        setTimeout(() => URL.revokeObjectURL(url), 10000);
        flash('Exported as ' + name + '. It holds your source names and settings, so keep it private.');
      } catch (err) { if (!(err instanceof SignedOut)) flash(err.message, true); }
    };
    const upload = async file => {
      if (!file) return;
      fileResult = null;
      await act(async () => { fileResult = await json('POST', '/api/admin/setup', file); }, 'The settings file was imported.');
    };
    // One file, and one of rolly's own: checked here so a stray drop gets a plain answer at once.
    const take = list => {
      const files = [...(list || [])];
      if (!files.length) return;
      if (files.length > 1) { flash('Drop one file at a time.', true); return; }
      if (!/\.json$/i.test(files[0].name)) { flash('That is not a settings file. The files rolly exports end in .json.', true); return; }
      upload(files[0]);
    };
    const zone = h('div', {class: 'drop', id: 'dropZone', on: {
      dragenter: e => { if (carriesFiles(e)) { e.preventDefault(); zone.classList.add('over'); } },
      dragover: e => { if (carriesFiles(e)) { e.preventDefault(); e.dataTransfer.dropEffect = 'copy'; zone.classList.add('over'); } },
      dragleave: e => { if (!zone.contains(e.relatedTarget)) zone.classList.remove('over'); },
      drop: e => { e.preventDefault(); zone.classList.remove('over'); take(e.dataTransfer.files); },
    }},
      h('b', null, 'Drop a settings file here to import it'),
      h('span', {class: 'note'}, 'or'),
      h('button', {type: 'button', on: {click: () => $('setupFile').click()}}, 'Choose a file…'),
      h('input', {type: 'file', id: 'setupFile', accept: '.json,application/json', hidden: true, 'aria-label': 'Choose a settings file to import',
        on: {change: e => { const files = [...e.target.files]; e.target.value = ''; take(files); }}}),
      h('span', {class: 'note'}, 'A .json file that rolly exported. A backup of the whole rolodex is saved first.'));
    const s = fileResult && fileResult.summary;
    const line = (n, one, more) => n ? num(n) + ' ' + many(n, one, more) : null;
    const did = s ? [line(s.lists_added, 'list added', 'lists added'), line(s.choices_added, 'choice added', 'choices added'), line(s.fields_added, 'field added', 'fields added'),
      line(s.views_added, 'view added', 'views added'), line(s.changed, 'thing updated', 'things updated'), line(s.settings, 'setting changed', 'settings changed')].filter(Boolean) : [];
    return h('section', {class: 'panel'}, h('h2', null, 'Export or import settings, to or from a file'),
      h('p', {class: 'sub'}, 'One file holds everything on these screens except the tokens: your settings, lists, fields and views. It is the shape of the rolodex, with no people in it. Export it to keep a copy, or import it into another rolodex.'),
      h('h3', null, 'Export'),
      h('div', {class: 'line wrapline'},
        h('button', {type: 'button', class: 'primary', on: {click: download}}, 'Export settings to a file')),
      h('h3', null, 'Import'),
      zone,
      h('ul', {class: 'ev'},
        h('li', null, 'Importing only adds and updates. Anything of yours the file does not mention stays as it is, and nothing is deleted.'),
        h('li', null, 'Tokens are never in the file.'),
        h('li', null, 'The file holds your source names and settings. Treat it as private.')),
      s && h('div', {class: 'callout', role: 'status'},
        h('b', null, did.length ? did.join(', ') + '.' : 'Nothing needed changing: this rolodex already matches the file.'),
        (s.skipped || []).length > 0 && [h('p', null, 'Left out:'), h('ul', {class: 'ev'}, s.skipped.map(x => h('li', null, x)))],
        h('p', {class: 'note'}, 'The backup from just before is at ', h('code', null, fileResult.backup))));
  }

  // A file dropped beside the box would otherwise make the browser leave this page to open it.
  const carriesFiles = e => !!e.dataTransfer && [...e.dataTransfer.types].includes('Files');
  for (const ev of ['dragover', 'drop']) window.addEventListener(ev, e => {
    if (!carriesFiles(e) || (e.target.closest && e.target.closest('#dropZone'))) return;
    e.preventDefault(); e.dataTransfer.dropEffect = 'none';
  });

  // ---- drawing ----

  const PANES = {rolodex: () => settingsPane('rolodex'), invite: () => settingsPane('invite'), search: () => settingsPane('search'), hunter: hunterPane,
    fields: fieldsPane, lists: listsPane, views: viewsPane, agents: agentsPane, file: filePane};

  // What each line of the side menu says about itself: a count, on or off, or unsaved.
  function badge(key) {
    if (!boot) return '';
    if (SETUP.screens[key] && changedOn(key).length) return 'Not saved';
    if (key === 'views' && dirtyViews()) return 'Not saved';
    if (key === 'search') return boot.meta.settings.meaning_model ? 'On' : 'Off';
    if (key === 'hunter') return hunterOn() ? 'On' : 'Off';
    if (key === 'fields') return num(boot.meta.fields.length);
    if (key === 'lists') return num(lists().length);
    if (key === 'views') return num(boot.meta.views.length);
    if (key === 'agents') { const n = (boot.tokens || []).filter(t => !t.revoked_at).length; return n ? num(n) : ''; }
    return '';
  }
  function drawMenu() {
    for (const b of $('tabs').querySelectorAll('[data-tab]')) {
      if (b.dataset.tab === tab) b.setAttribute('aria-current', 'page'); else b.removeAttribute('aria-current');
      const text = badge(b.dataset.tab), el = b.querySelector('.badge');
      el.textContent = text; el.classList.toggle('unsaved', text === 'Not saved');
    }
  }
  for (const b of $('tabs').querySelectorAll('[data-tab]')) b.prepend(icon(b.dataset.tab));

  function draw() {
    if (!boot) return;
    // Redrawing replaces the controls, so the one being used is found again by its name.
    const active = document.activeElement, mark = active && active.dataset ? active.dataset.f : '', id = active ? active.id : '';
    if (helpFrom && !helpFrom.isConnected) closeHelp();
    fill($('pane'), PANES[tab]());
    drawMenu();
    let again = null;
    if (mark) again = [...$('pane').querySelectorAll('[data-f]')].find(el => el.dataset.f === mark);
    if (!again && id) again = $(id);
    if (again && !again.disabled) again.focus();
  }
  // '#settings' is where the one settings screen used to be.
  const tabFor = hash => hash === 'settings' || !TABS.includes(hash) ? TABS[0] : hash;
  function go(next) {
    tab = tabFor(next);
    if (tab !== 'agents') secret = null;      // a secret is not kept behind another screen
    if (tab !== 'hunter') { wizard = null; if (hunterNow && hunterNow.replace) hunterNow.replace = null; }
    if (location.hash !== '#' + tab) history.replaceState(null, '', '#' + tab);
    flash('');
    closeHelp();
    draw();
  }

  $('tabs').addEventListener('click', e => { const b = e.target.closest('[data-tab]'); if (b) go(b.dataset.tab); });
  window.addEventListener('hashchange', () => go(location.hash.slice(1)));
  window.addEventListener('pagehide', () => { secret = null; });
  tab = tabFor(location.hash.slice(1));
  load().catch(err => { if (!(err instanceof SignedOut)) { $('app').hidden = false; flash(err.message, true); } });
})();
