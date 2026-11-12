// @paqad-rule-script
// rule_id: RL-642f
// source: docs/instructions/rules/project/standard-schema.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "A validate call whose receiver starts on an earlier line is reported even when that line awaits it; a call returned to an awaiting caller is accepted."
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

for (const file of files) {
  if (!SOURCE.test(file) || file.endsWith('.d.ts') || SKIP.test(file)) continue;
  const raw = read(file);
  if (raw === null) continue;
  const code = strip(raw);
  const aliases = new Set();
  const aliasRe = /\b(?:const|let|var)\s+([A-Za-z_$][\w$]*)\s*=\s*[\w$.?]+\s*\[\s*(['"])~standard\2\s*\]/g;
  let m;
  while ((m = aliasRe.exec(raw))) if (code[m.index] === raw[m.index]) aliases.add(m[1]);
  const callRe = /(\[\s*(['"])~standard\2\s*\]|\b([A-Za-z_$][\w$]*))\s*\??\.\s*validate\s*\(/g;
  while ((m = callRe.exec(raw))) {
    if (code[m.index] !== raw[m.index] || code[m.index + m[0].length - 1] !== '(') continue;
    if (m[3] !== undefined && !aliases.has(m[3])) continue;
    const lineStart = code.lastIndexOf('\n', m.index) + 1;
    const prefix = code.slice(lineStart, m.index);
    if (/\b(await|return)\s+(\(\s*)?[\w$.?]*$/.test(prefix)) continue;
    const close = (() => {
      let depth = 0;
      for (let p = m.index + m[0].length - 1; p < code.length; p++) {
        if (code[p] === '(') depth++;
        else if (code[p] === ')' && --depth === 0) return p;
      }
      return -1;
    })();
    if (close > 0 && /^\s*\.\s*then\s*\(/.test(code.slice(close + 1, close + 40))) continue;
    findings.push({
      file,
      line: lineAt(raw, m.index),
      severity: 'high',
      message: `${file} calls ~standard.validate without await. Write await before the call, since validate may return a Promise, and read issues and value from the awaited result.`,
    });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-642f', kind: 'deterministic', findings }));
