// @paqad-rule-script
// rule_id: RL-4013
// source: docs/instructions/rules/project/standard-schema.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "A try block in an outer function also counts for a call made inside a callback nested in it."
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

function matchBrace(code, open) {
  let depth = 0;
  for (let k = open; k < code.length; k++) {
    if (code[k] === '{') depth++;
    else if (code[k] === '}' && --depth === 0) return k;
  }
  return -1;
}

function innermostTry(code, pos) {
  const stack = [];
  for (let k = 0; k < pos; k++) {
    if (code[k] === '{') stack.push({ open: k, isTry: /\btry\s*$/.test(code.slice(Math.max(0, k - 12), k)) });
    else if (code[k] === '}') stack.pop();
  }
  for (let s = stack.length - 1; s >= 0; s--) if (stack[s].isTry) return stack[s].open;
  return -1;
}

for (const file of files) {
  if (!SOURCE.test(file) || file.endsWith('.d.ts') || SKIP.test(file)) continue;
  const raw = read(file);
  if (raw === null) continue;
  const code = strip(raw);
  const callRe = /\bjsonSchema\s*\??\.\s*(input|output)\s*(\?\.\s*)?\(/g;
  let m;
  while ((m = callRe.exec(code))) {
    const line = lineAt(raw, m.index);
    const tryOpen = innermostTry(code, m.index);
    if (tryOpen < 0) {
      findings.push({
        file,
        line,
        severity: 'high',
        message: `${file} calls jsonSchema.${m[1]} outside a try block. Wrap the call in try/catch and throw a named declaration error from the catch.`,
      });
      continue;
    }
    const tryClose = matchBrace(code, tryOpen);
    const after = code.slice(tryClose + 1);
    const catchHead = /^\s*catch\s*(\([^)]*\))?\s*\{/.exec(after);
    let body = '';
    if (catchHead) {
      const open = tryClose + 1 + catchHead[0].length - 1;
      body = code.slice(open, matchBrace(code, open) + 1);
    }
    if (/\bthrow\s+(new\s+)?[A-Za-z_$][\w$.]*\s*\(/.test(body)) continue;
    findings.push({
      file,
      line,
      severity: 'high',
      message: `${file} calls jsonSchema.${m[1]} in a try whose catch does not throw a named declaration error. In the catch, throw the declaration error that names the class and property, such as invalidSchema(...).`,
    });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-4013', kind: 'deterministic', findings }));
