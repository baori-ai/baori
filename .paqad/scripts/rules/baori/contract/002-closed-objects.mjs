// @paqad-rule-script
// rule_id: RL-8b38
// source: docs/instructions/rules/baori/contract.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "A map (additionalProperties set to a schema, or true with no properties) counts as closed. Members of allOf, oneOf or anyOf count as closed when the combining schema has unevaluatedProperties false; if, then, else, not and contains are partial checks and are not judged themselves."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SCHEMA = /^packages\/contract\/schema\/[^/]+\.json$/;

function parse(text) {
  const lines = new WeakMap();
  let i = 0, line = 1, seen = 0;
  const at = () => { for (; seen < i; seen++) if (text[seen] === '\n') line++; return line; };
  const ws = () => { while (i < text.length && ' \t\n\r'.includes(text[i])) i++; };
  const STR = /"(?:[^"\\]|\\.)*"/y, LIT = /-?\d+(?:\.\d+)?(?:[eE][+-]?\d+)?|true|false|null/y;
  const tok = (re) => { re.lastIndex = i; const m = re.exec(text); i = re.lastIndex; return JSON.parse(m[0]); };
  const val = () => {
    ws();
    const c = text[i];
    if (c !== '{' && c !== '[') return tok(c === '"' ? STR : LIT);
    const node = c === '{' ? {} : [];
    lines.set(node, at());
    i++; ws();
    while (text[i] !== (c === '{' ? '}' : ']')) {
      if (c === '{') { const k = tok(STR); ws(); i++; Object.defineProperty(node, k, { value: val(), enumerable: true, writable: true }); } else node.push(val());
      ws(); if (text[i] === ',') { i++; ws(); }
    }
    i++;
    return node;
  };
  return { root: val(), lines };
}

const isObj = (n) => n !== null && typeof n === 'object' && !Array.isArray(n);
const closesUnevaluated = (s) => s.unevaluatedProperties === false;

for (const file of files) {
  if (!SCHEMA.test(file)) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  try { JSON.parse(text); } catch { findings.push({ file, line: 1, severity: 'high', message: `${file} is not valid JSON, so this rule cannot read it. Fix: correct the JSON.` }); continue; }
  const { root, lines } = parse(text);
  if (!isObj(root)) continue;
  // A local $defs entry is covered when every $ref to it sits in a combinator of a schema closed by unevaluatedProperties.
  const refs = new Map();
  const collect = (n, coveredRef) => {
    if (Array.isArray(n)) return n.forEach((x) => collect(x, false));
    if (!isObj(n)) return;
    const m = typeof n.$ref === 'string' && /^#\/\$defs\/([^/]+)$/.exec(n.$ref);
    if (m) { const r = refs.get(m[1]) ?? { all: 0, covered: 0 }; r.all++; if (coveredRef) r.covered++; refs.set(m[1], r); }
    for (const [k, v] of Object.entries(n)) {
      if (['enum', 'const', 'default', 'examples'].includes(k)) continue;
      if (['allOf', 'oneOf', 'anyOf'].includes(k) && Array.isArray(v) && closesUnevaluated(n)) v.forEach((x) => collect(x, true));
      else collect(v, false);
    }
  };
  collect(root, false);
  const coveredDef = (name) => { const r = refs.get(name); return r !== undefined && r.all === r.covered; };

  const check = (s, ptr, judged, covered) => {
    if (!isObj(s)) return;
    const objectish = s.type === 'object' || (Array.isArray(s.type) && s.type.includes('object')) || isObj(s.properties);
    const ap = s.additionalProperties, up = s.unevaluatedProperties;
    const map = (isObj(ap) || isObj(up)) || (ap === true && !isObj(s.properties) && !isObj(s.patternProperties));
    if (judged && objectish && ap !== false && up !== false && !covered && !map) {
      findings.push({ file, line: lines.get(s) ?? 1, severity: 'high', message: `${file} ${ptr || '/'} is an open object: an unknown field is accepted. Fix: add "additionalProperties": false, or "unevaluatedProperties": false on the schema that combines it with allOf; for a map, set additionalProperties to the value schema.` });
    }
    const esc = (k) => k.replace(/~/g, '~0').replace(/\//g, '~1');
    for (const k of ['properties', 'patternProperties', '$defs', 'definitions', 'dependentSchemas']) {
      if (!isObj(s[k])) continue;
      for (const [name, sub] of Object.entries(s[k])) {
        const isDef = k === '$defs' || k === 'definitions';
        check(sub, `${ptr}/${k}/${esc(name)}`, k !== 'dependentSchemas', isDef && ptr === '' && coveredDef(name));
      }
    }
    for (const k of ['allOf', 'oneOf', 'anyOf', 'prefixItems']) {
      if (Array.isArray(s[k])) s[k].forEach((sub, i) => check(sub, `${ptr}/${k}/${i}`, k !== 'allOf', k !== 'prefixItems' && (covered || closesUnevaluated(s))));
    }
    for (const k of ['items', 'additionalProperties', 'unevaluatedProperties', 'propertyNames', 'unevaluatedItems']) check(s[k], `${ptr}/${k}`, k !== 'propertyNames', false);
    for (const k of ['if', 'then', 'else', 'not', 'contains']) check(s[k], `${ptr}/${k}`, false, false);
  };
  check(root, '', true, false);
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-8b38', kind: 'deterministic', findings }));
