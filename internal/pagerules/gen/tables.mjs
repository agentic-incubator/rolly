// Makes internal/pagerules/collation_table.go and testdata/collation_golden.json.
//
// The rolodex page sorted with the browser's localeCompare and found duplicates with the browser's
// Unicode normalising. Go's standard library has neither, so this script asks a JavaScript engine
// (Node) for the answers and writes them down as Go tables. It reads no contact data: every string in
// the golden file is made up.
//
// Run from the repo root:   node internal/pagerules/gen/tables.mjs
// Then:                     gofmt -w internal/pagerules/collation_table.go && go test ./internal/pagerules
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const LOCALE = 'en';
const base = new Intl.Collator(LOCALE, { sensitivity: 'base' });
const accent = new Intl.Collator(LOCALE, { sensitivity: 'accent' });
const variant = new Intl.Collator(LOCALE, { sensitivity: 'variant' });

// The characters the table covers. Anything else is handled by a rule in collation.go.
const ranges = [
  [0x0009, 0x000d], [0x0020, 0x007e], [0x00a0, 0x024f], [0x0300, 0x036f], [0x0370, 0x03ff], [0x0400, 0x052f],
  [0x1e00, 0x1eff], [0x2000, 0x206f], [0x2070, 0x209f], [0x20a0, 0x20bf], [0x2100, 0x214f], [0xfe00, 0xfe0f], [0xfeff, 0xfeff],
];
const assigned = /[\p{L}\p{M}\p{N}\p{P}\p{S}\p{Z}\p{Cf}\t\n\v\f\r]/u;
const chars = [];
for (const [lo, hi] of ranges) for (let cp = lo; cp <= hi; cp++) { const ch = String.fromCodePoint(cp); if (assigned.test(ch)) chars.push(ch); }

const isMark = ch => /^\p{M}$/u.test(ch);
const alnum = 'abcdefghijklmnopqrstuvwxyz0123456789';
const pairs = []; for (const a of alnum) for (const b of alnum) pairs.push(a + b);

// 1. Sort the characters into three piles: ones the sort ignores, ones that sort as several letters
//    (æ as "ae", ™ as "tm"), and ones with a place of their own.
const ignorable = new Set(), expands = new Map(), own = [];
for (const ch of chars) {
  if (base.compare(ch, '') === 0) { ignorable.add(ch); continue; }
  if (ch.length === 1 && ch.charCodeAt(0) < 128) { own.push(ch); continue; }
  const flat = ch.normalize('NFKD').replace(/\p{M}/gu, '').toLowerCase();
  if (flat.length > 1 && [...flat].every(c => alnum.includes(c)) && base.compare(ch, flat) === 0) { expands.set(ch, flat); continue; }
  if (/^\p{L}$/u.test(ch) && ![...alnum].some(c => base.compare(ch, c) === 0)) { const hit = pairs.find(p => base.compare(ch, p) === 0); if (hit) { expands.set(ch, hit); continue; } }
  own.push(ch);
}

// 2. Primary rank: the place of a character when accents and case are ignored. Characters that are
//    the same at this level share a rank.
own.sort((a, b) => base.compare(a, b) || (a < b ? -1 : a > b ? 1 : 0));
const primary = new Map(); let rank = 0;
own.forEach((ch, i) => { if (i === 0 || base.compare(own[i - 1], ch) !== 0) rank++; primary.set(ch, rank); });
const maxPrimary = rank;
const groups = new Map(); for (const ch of own) { const r = primary.get(ch); if (!groups.has(r)) groups.set(r, []); groups.get(r).push(ch); }

// 3. Secondary weight: accents. Marks are ranked by sorting "a" + mark. A letter that differs from its
//    plain form but has no mark to peel off (ø, ł, đ) is placed among the marks by comparing it with
//    plain + mark.
const marks = chars.filter(ch => ignorable.has(ch) && isMark(ch) && accent.compare('a' + ch, 'a') !== 0);
marks.sort((a, b) => accent.compare('a' + a, 'a' + b) || (a < b ? -1 : 1));
const slots = []; // [sort position, kind, char]
marks.forEach((m, i) => slots.push([i, 0, m]));
const letterSecondary = new Map(); // char -> {head, pos} for letters with no mark to peel off
for (const [, members] of groups) {
  const head = members.find(c => c.length === 1 && c.charCodeAt(0) < 128) || [...members].sort((a, b) => variant.compare(a, b))[0];
  for (const ch of members) {
    if (ch === head || accent.compare(ch, head) === 0) continue;
    const nfd = ch.normalize('NFD');
    if (nfd !== ch && [...nfd].slice(1).every(isMark) && primary.get([...nfd][0]) === primary.get(head)) continue; // handled by peeling
    let pos = -0.5; let same = null;
    marks.forEach((m, i) => { const c = accent.compare(head + m, ch); if (c < 0) pos = i + 0.5; else if (c === 0 && same === null) same = i; });
    letterSecondary.set(ch, same !== null ? { pos: same } : { pos });
  }
}
const positions = [...new Set([...marks.map((_, i) => i), ...[...letterSecondary.values()].map(v => v.pos)])].sort((a, b) => a - b);
const secOf = pos => positions.indexOf(pos) + 2; // 1 is "no accent"
const markWeight = new Map(marks.map((m, i) => [m, secOf(i)]));

// 4. Tertiary weight: what is left (ª against a, fullwidth forms). 1 is the plain form.
const tertiary = new Map();
for (const [, members] of groups) {
  const bySec = new Map();
  for (const ch of members) { const key = [...members].filter(o => accent.compare(o, ch) === 0).sort()[0]; if (!bySec.has(key)) bySec.set(key, []); bySec.get(key).push(ch); }
  for (const same of bySec.values()) { same.sort((a, b) => variant.compare(a, b) || (a < b ? -1 : 1)); let t = 0; same.forEach((ch, i) => { if (i === 0 || variant.compare(same[i - 1], ch) !== 0) t++; tertiary.set(ch, t); }); }
}

// 5. Each character as a list of [primary, secondary, tertiary].
function elements(ch) {
  if (expands.has(ch)) return [...expands.get(ch)].map(c => [primary.get(c), 1, 2]);
  if (ignorable.has(ch)) return markWeight.has(ch) ? [[0, markWeight.get(ch), 1]] : [];
  const nfd = [...ch.normalize('NFD')];
  if (nfd.length > 1 && nfd.slice(1).every(isMark) && primary.has(nfd[0]) && primary.get(nfd[0]) === primary.get(ch)) {
    return [[primary.get(nfd[0]), 1, tertiary.get(nfd[0]) || 1], ...nfd.slice(1).filter(m => markWeight.has(m)).map(m => [0, markWeight.get(m), 1])];
  }
  const ls = letterSecondary.get(ch);
  return ls ? [[primary.get(ch), 1, 1], [0, secOf(ls.pos), 1]] : [[primary.get(ch), 1, tertiary.get(ch) || 1]];
}

// 6. The fold the duplicate finder uses: split off accents, drop them, lower-case, keep a-z and 0-9.
const fold = [];
for (let cp = 0x80; cp <= 0x2ffff; cp++) {
  if (cp >= 0xd800 && cp <= 0xdfff) continue;
  const s = String.fromCodePoint(cp).normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase().replace(/[^a-z0-9]/g, '');
  if (s) fold.push([cp, s]);
}

const hex = cp => '0x' + cp.toString(16).padStart(4, '0');
let go = `// Code generated by internal/pagerules/gen/tables.mjs. DO NOT EDIT.
//
// Made from the sorting rules of a JavaScript engine (Intl.Collator, locale "${LOCALE}", ICU ${process.versions.icu},
// Unicode ${process.versions.unicode}). See collation.go for how the tables are used.

package pagerules

// The highest primary rank in the table, and the rank of the digit 0. Symbols the table does not list
// sort just before the digits; letters it does not list sort after everything in it.
const (
	collationMaxPrimary = ${maxPrimary}
	collationZeroRank   = ${primary.get('0')}
)

// collationTable gives, for each character, its sorting elements: {primary, secondary, tertiary}. A
// character with no elements is ignored by the sort.
var collationTable = map[rune][]collationElement{
`;
for (const ch of chars) go += `\t${hex(ch.codePointAt(0))}: {${elements(ch).map(e => `{${e.join(', ')}}`).join(', ')}},\n`;
go += `}

// asciiFold gives, for each character that is a plain letter or digit under its accents, that letter
// or digit in lower case. The duplicate finder compares names with it.
var asciiFold = map[rune]string{
`;
for (let i = 0; i < fold.length; i += 8) go += '\t' + fold.slice(i, i + 8).map(([cp, s]) => `${hex(cp)}: ${JSON.stringify(s)}`).join(', ') + ',\n';
go += '}\n';
fs.writeFileSync(path.join(here, '..', 'collation_table.go'), go);

// 7. The golden file: made-up strings in the order the JavaScript engine sorts them. Strings in the
//    same group compare as equal.
const samples = [
  '', ' ', 'a', 'A', 'á', 'à', 'ä', 'â', 'ā', 'ª', 'aa', 'ab', 'a b', 'a-b', 'a.b', 'a,b', "a'b", 'a’b', 'a_b', 'a&b', 'a+b', 'a/b', 'a|b', 'a@b', 'a(b)', 'a!b', 'a?b', 'a;b', 'a:b', 'a%b', 'a[b]',
  'example', 'exámple', 'éxample', 'Example', 'examples', 'exam ple', 'exam-ple', 'sample', 'sämple', 'samples', 'sam', 'sám', 'zoe', 'zoë', 'zoé', 'zo',
  'muller', 'müller', 'mueller', 'munoz', 'muñoz', 'munro', 'jedrzej', 'jędrzej', 'jeff', 'rios', 'ríos', 'ripley', 'tari', 'tarı', 'tarr', 'puhr', 'pühr', 'pukka',
  'celeste', 'cécile', 'cecile', 'barbara', 'bárbara', 'maria', 'maría', 'marie', 'zizek', 'žižek', 'zizou', 'lukasz', 'łukasz', 'lulu', 'orsted', 'ørsted', 'osted', 'dokic', 'đokić', 'dole',
  'aether', 'æther', 'af', 'strasse', 'straße', 'strast', 'oeuvre', 'œuvre', 'of', 'thorn', 'þorn', 'tz', 'ijs', 'ĳs', 'ik',
  "o'brien", 'obrien', 'o brien', 'o-brien', 'o’brien', 'de la cruz', 'dela cruz', 'delacruz', 'de-la-cruz', 'smith-jones', 'smith jones', 'smithjones', 'smith', 'st. john', 'st john', 'stjohn',
  '0', '1', '2', '10', '9', '3m', '7 eleven', '42', 'a1', 'a2', 'a10', '1a', '2 + 2', '100%',
  'acme ®', 'acme™', 'acme', 'acme tm', 'acme (uk)', 'acme, inc.', 'acme inc', 'acme – east', 'acme — east', 'acme - east', 'acme • east', 'acme east',
  'i̇zmir', 'izmir', 'ızmir', 'istanbul', 'j', 'resume', 'résumé', 'resumé', 'résume', 'role', 'rôle', 'roles',
  'αλεξης', 'αλέξης', 'βeta', 'иван', 'иванов', 'ивáн', 'яна', 'zz', 'zebra', 'שלום', 'سلام', '김', '이', '마이크', '中', '文',
  'founder | ceo', 'founder & ceo', 'founder, ceo', 'founder/ceo', 'founder ceo', 'founder', 'ai ♾ lab', 'ai lab', 'chef 🧂', 'chef', 'queen 👑', 'queen', 'star️', 'star',
  'x + y', 'x - y', 'x y', 'xy', 'c++', 'c#', 'c', 'c.', '.net', 'net', '$5', '€5', '5', '#1', '@home', 'home',
];
const uniq = [...new Set(samples)];
const coll = new Intl.Collator(LOCALE);
uniq.sort((a, b) => coll.compare(a, b) || (a < b ? -1 : 1));
const sorted = []; uniq.forEach((s, i) => { if (i > 0 && coll.compare(uniq[i - 1], s) === 0) sorted[sorted.length - 1].push(s); else sorted.push([s]); });
const foldWords = ['Zoë Example', 'JOSÉ-MARÍA', "O'Brien", 'Łukasz', 'Ørsted', 'Åsa', 'İzmir', 'ıstanbul', 'Straße', 'Ægir', 'D’Arcy 3rd', 'Nguyễn', 'Çelik', 'Ångström K', '김 Example', 'Иван', 'x̧y', 'ﬁne', '①②'];
const folds = foldWords.map(w => [w, w.normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase().replace(/[^a-z0-9]/g, '')]);
fs.writeFileSync(path.join(here, '..', 'testdata', 'collation_golden.json'),
  JSON.stringify({ made_by: 'internal/pagerules/gen/tables.mjs', locale: LOCALE, icu: process.versions.icu, sorted, folds }, null, 1) + '\n');
console.log(`table: ${chars.length} characters, ${maxPrimary} primary ranks, ${marks.length} marks, ${expands.size} that sort as several letters, ${letterSecondary.size} letters placed among the marks; fold: ${fold.length}; golden: ${uniq.length} strings in ${sorted.length} groups`);
