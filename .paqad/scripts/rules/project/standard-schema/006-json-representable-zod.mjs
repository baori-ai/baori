// @paqad-rule-script
// rule_id: RL-0985
// source: docs/instructions/rules/project/standard-schema.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Only TypeScript files under an app/ folder are judged, as that is where steps, agents, tools and their schemas live; a zod schema defined elsewhere and imported into a step is not seen."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SKIP = /(^|\/)(node_modules|dist)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\/|^(\.paqad|\.claude|\.codex|\.idea|\.agents)\//;
const SOURCE = /\.(ts|tsx|mts|cts)$/;

function read(file) {
  try {
    return readFileSync(join(projectRoot, file), 'utf8');
  } catch (error) {
    if (error.code === 'ENOENT') return null;
    process.stderr.write(`cannot read ${file}: ${error.message}\n`);
    process.exit(2);
  }
}

function strip(text) {
  const blank = (s) => s.replace(/[^\n]/g, ' ');
  const n = text.length;
  let out = '';
  let i = 0;
  while (i < n) {
    const c = text[i];
    const d = text[i + 1];
    if (c === '/' && d === '/') {
      let j = text.indexOf('\n', i);
      if (j < 0) j = n;
      out += blank(text.slice(i, j));
      i = j;
    } else if (c === '/' && d === '*') {
      let j = text.indexOf('*/', i + 2);
      j = j < 0 ? n : j + 2;
      out += blank(text.slice(i, j));
      i = j;
    } else if (c === '"' || c === "'" || c === '`') {
      let j = i + 1;
      while (j < n && text[j] !== c && !(c !== '`' && text[j] === '\n')) j += text[j] === '\\' ? 2 : 1;
      j = Math.min(j, n);
      out += c + blank(text.slice(i + 1, j));
      if (j < n && text[j] === c) {
        out += c;
        j++;
      }
      i = j;
    } else {
      out += c;
      i++;
    }
  }
  return out;
}

function lineAt(text, pos) {
  let line = 1;
  for (let k = 0; k < pos; k++) if (text[k] === '\n') line++;
  return line;
}
function zodNames(code, raw) {
  const names = new Set();
  const re = /\bimport\s+(?!type\b)([^'"]*?)\s*\bfrom\s*(['"])/g;
  let m;
  while ((m = re.exec(code))) {
    const q = m.index + m[0].length - 1;
    const end = raw.indexOf(raw[q], q + 1);
    const spec = raw.slice(q + 1, end);
    if (spec !== 'zod' && !/^zod\/(v4|v3|mini|v4-mini)$/.test(spec)) continue;
    const clause = m[1];
    const ns = /\*\s+as\s+([A-Za-z_$][\w$]*)/.exec(clause);
    if (ns) names.add(ns[1]);
    const def = /^([A-Za-z_$][\w$]*)\s*(,|$)/.exec(clause.trim());
    if (def) names.add(def[1]);
    const braces = /\{([^}]*)\}/.exec(clause);
    if (braces) {
      for (const part of braces[1].split(',')) {
        const p = part.trim().replace(/^type\s+/, '');
        const as = /^z\s+as\s+([A-Za-z_$][\w$]*)$/.exec(p);
        if (p === 'z') names.add('z');
        else if (as) names.add(as[1]);
      }
    }
  }
  return names;
}

function chainRoot(code, dot) {
  let i = dot - 1;
  let root = null;
  for (;;) {
    while (i >= 0 && /\s/.test(code[i])) i--;
    if (code[i] === ')' || code[i] === ']') {
      const close = code[i];
      const open = close === ')' ? '(' : '[';
      let depth = 0;
      for (; i >= 0; i--) {
        if (code[i] === close) depth++;
        else if (code[i] === open && --depth === 0) break;
      }
      i--;
      while (i >= 0 && /\s/.test(code[i])) i--;
    }
    const end = i + 1;
    while (i >= 0 && /[\w$]/.test(code[i])) i--;
    if (end === i + 1) return root;
    root = code.slice(i + 1, end);
    let k = i;
    while (k >= 0 && /\s/.test(code[k])) k--;
    if (code[k] === '.') {
      i = code[k - 1] === '?' ? k - 2 : k - 1;
      continue;
    }
    return root;
  }
}

function zodRoots(code, names) {
  const roots = new Set(names);
  const re = /\b(?:const|let|var)\s+([A-Za-z_$][\w$]*)(?:\s*:[^=]+)?\s*=\s*([A-Za-z_$][\w$]*)\s*\./g;
  let m;
  while ((m = re.exec(code))) if (names.has(m[2])) roots.add(m[1]);
  return roots;
}

function closeParen(code, open) {
  let depth = 0;
  for (let k = open; k < code.length; k++) {
    if (code[k] === '(') depth++;
    else if (code[k] === ')' && --depth === 0) return k;
  }
  return -1;
}

const APP = /(^|\/)app\/.*\.(ts|tsx|mts|cts)$/;
const UNREPRESENTABLE = ['date', 'bigint', 'map', 'set', 'symbol', 'custom', 'transform', 'function', 'nan', 'undefined', 'void', 'promise', 'int64', 'uint64'];

for (const file of files) {
  if (!APP.test(file) || file.endsWith('.d.ts') || SKIP.test(file)) continue;
  const raw = read(file);
  if (raw === null) continue;
  const code = strip(raw);
  const names = zodNames(code, raw);
  if (names.size === 0) continue;
  const roots = zodRoots(code, names);
  const re = /([A-Za-z_$][\w$]*)\s*\.\s*(?:coerce\s*\.\s*)?([A-Za-z_$][\w$]*)\s*\(/g;
  let m;
  while ((m = re.exec(code))) {
    if (!names.has(m[1]) || !UNREPRESENTABLE.includes(m[2])) continue;
    if (m.index > 0 && /[\w$.]/.test(code[m.index - 1])) continue;
    findings.push({
      file,
      line: lineAt(raw, m.index),
      severity: 'high',
      message: `${file} uses ${m[1]}.${m[2]}() in a schema, which JSON Schema cannot represent. Use a representable type instead, such as z.string() with a format or z.array() or z.object().`,
    });
  }
  const chained = /\.\s*transform\s*\(/g;
  while ((m = chained.exec(code))) {
    const bare = /(?:^|[^\w$.])([A-Za-z_$][\w$]*)\s*$/.exec(code.slice(Math.max(0, m.index - 40), m.index));
    if (bare && names.has(bare[1])) continue;
    if (!roots.has(chainRoot(code, m.index))) continue;
    findings.push({
      file,
      line: lineAt(raw, m.index),
      severity: 'high',
      message: `${file} calls .transform() on a Zod schema, which JSON Schema cannot represent. Remove the transform from the schema and convert the value in the step code after validation.`,
    });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-0985', kind: 'deterministic', findings }));
