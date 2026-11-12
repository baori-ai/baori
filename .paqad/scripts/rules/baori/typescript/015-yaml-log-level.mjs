// @paqad-rule-script
// rule_id: RL-108f
// source: docs/instructions/rules/baori/typescript.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Judges only the argument text of each yaml parse call: options passed through a variable, or warnings surfaced by reading doc.warnings without logLevel, are reported."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const strip = (text) => {
  let out = '';
  let i = 0;
  const n = text.length;
  const blank = (s) => s.replace(/[^\n]/g, ' ');
  while (i < n) {
    const c = text[i];
    const d = text[i + 1];
    if (c === '/' && d === '/') {
      let j = text.indexOf('\n', i);
      if (j === -1) j = n;
      out += blank(text.slice(i, j));
      i = j;
    } else if (c === '/' && d === '*') {
      let j = text.indexOf('*/', i + 2);
      j = j === -1 ? n : j + 2;
      out += blank(text.slice(i, j));
      i = j;
    } else if (c === "'" || c === '"' || c === '`') {
      let j = i + 1;
      let depth = 0;
      while (j < n) {
        if (text[j] === '\\') { j += 2; continue; }
        if (c === '`' && text[j] === '$' && text[j + 1] === '{') { depth++; j += 2; continue; }
        if (c === '`' && depth > 0 && text[j] === '}') { depth--; j++; continue; }
        if (depth === 0 && text[j] === c) break;
        if (c !== '`' && text[j] === '\n') break;
        j++;
      }
      j = Math.min(j + 1, n);
      out += c + blank(text.slice(i + 1, j - 1)) + (j - 1 > i ? text[j - 1] : '');
      i = j;
    } else {
      out += c;
      i++;
    }
  }
  return out;
};

const yamlParseCalls = (text, code) => {
  const direct = new Set();
  const spaces = new Set();
  for (const m of text.matchAll(/import\s+(?:([\w$]+)\s*,\s*)?\{([^}]*)\}\s*from\s*['"]yaml['"]/g)) {
    if (m[1]) spaces.add(m[1]);
    for (const part of m[2].split(',')) {
      const pm = /^\s*(?:type\s+)?(parse|parseDocument|parseAllDocuments)(?:\s+as\s+([\w$]+))?\s*$/.exec(part);
      if (pm && !/^\s*type\s/.test(part)) direct.add(pm[2] ?? pm[1]);
    }
  }
  for (const m of text.matchAll(/import\s+(?:\*\s*as\s+)?([\w$]+)\s+from\s*['"]yaml['"]/g)) spaces.add(m[1]);
  for (const m of text.matchAll(/(?:const|let|var)\s+([\w$]+)\s*=\s*require\(\s*['"]yaml['"]\s*\)/g)) spaces.add(m[1]);
  const names = [...direct].map((n) => n.replace(/\$/g, '\\$'));
  for (const s of spaces) names.push(`${s.replace(/\$/g, '\\$')}\\.(?:parse|parseDocument|parseAllDocuments)`);
  if (names.length === 0) return [];
  const call = new RegExp(`(?<![\\w$.])(?:${names.join('|')})\\s*\\(`, 'g');
  return [...code.matchAll(call)].map((m) => ({ index: m.index, open: m.index + m[0].length - 1 }));
};

const closeOf = (code, open) => {
  let depth = 0;
  for (let i = open; i < code.length; i++) {
    if (code[i] === '(') depth++;
    else if (code[i] === ')') {
      depth--;
      if (depth === 0) return i;
    }
  }
  return code.length;
};

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SOURCE = /^packages\/[^/]+\/src\/.*\.(ts|mts|js|mjs)$/;
const SKIP = /^\.paqad\/scripts\/rules\/.*\/__fixtures__\/|\.(test|spec)\.[cm]?[jt]s$/;
const QUIET = /\blogLevel\s*:\s*['"](error|silent)['"]/;

for (const file of files) {
  if (!SOURCE.test(file) || SKIP.test(file)) continue;
  const text = readFileSync(join(projectRoot, file), 'utf8');
  const code = strip(text);
  for (const call of yamlParseCalls(text, code)) {
    const args = text.slice(call.open, closeOf(code, call.open) + 1);
    if (QUIET.test(args)) continue;
    const line = text.slice(0, call.index).split('\n').length;
    findings.push({
      file,
      line,
      message: "This yaml parse call can print warnings to console.warn. Pass { logLevel: 'error' } in its options.",
      severity: 'high',
    });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-108f', kind: 'deterministic', findings }));
