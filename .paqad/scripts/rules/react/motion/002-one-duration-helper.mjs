// @paqad-rule-script
// rule_id: RL-be3b
// source: docs/instructions/rules/react/motion.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Reads .ts and .tsx files under packages/view/src except packages/view/src/data/duration.ts, which holds durationMs, the one helper. Flags parseFloat, parseInt or Number on a line that names a --duration token, endsWith or replace with 's' or 'ms', and a regex literal that matches an ms or s unit suffix. A parse wrapped in a helper and called with a token name on another line, and unit handling by slice or character index, are not seen. Tests under packages/view/test are not read."
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const IN_SCOPE = /^packages\/view\/src\/.*\.tsx?$/;
const HELPER = 'packages/view/src/data/duration.ts';
const NUMBER_READ = /\b(?:parseFloat|parseInt|Number)\s*\(/;
const TOKEN = /(['"`])--duration[\w-]*/;
const SUFFIX = /\.(?:endsWith|replace|replaceAll)\(\s*(['"`])m?s\1/;
const UNIT_REGEX = /\/[^\/\n]*(?:ms\$|m\?s|\(ms\|s\)|\(s\|ms\)|\(\?:ms\|s\)|\(\?:s\|ms\))[^\/\n]*\/[a-z]*/;

for (const file of files) {
  if (!IN_SCOPE.test(file) || file === HELPER) continue;
  const text = read(file);
  if (text === null) continue;
  const { code } = scan(text);
  code.split('\n').forEach((line, i) => {
    const add = (message) => findings.push({ file, line: i + 1, message, severity: 'high' });
    if (TOKEN.test(line) && NUMBER_READ.test(line)) {
      add('This parses a --duration token by hand. Read it through durationMs in packages/view/src/data/duration.ts, which accepts both s and ms.');
    } else if (SUFFIX.test(line) || UNIT_REGEX.test(line)) {
      add('This handles an s or ms unit outside the duration helper. Read durations through durationMs in packages/view/src/data/duration.ts.');
    }
  });
}
report('RL-be3b');

function read(file) {
  const path = join(projectRoot, file);
  return existsSync(path) ? readFileSync(path, 'utf8') : null;
}

function scan(text) {
  let code = '';
  let bare = '';
  let prev = '';
  const n = text.length;
  const blank = (s) => s.replace(/[^\n]/g, ' ');
  let i = 0;
  while (i < n) {
    const c = text[i];
    const d = text[i + 1];
    if (c === '/' && (d === '/' || d === '*')) {
      let j = d === '/' ? text.indexOf('\n', i) : text.indexOf('*/', i + 2);
      j = j < 0 ? n : d === '/' ? j : j + 2;
      code += blank(text.slice(i, j));
      bare += blank(text.slice(i, j));
      i = j;
      continue;
    }
    if (c === '/' && /^$|[(,=:[!&|?{};+\-*%~^]/.test(prev)) {
      let k = i + 1;
      let inClass = false;
      while (k < n && text[k] !== '\n') {
        if (text[k] === '\\') k++;
        else if (text[k] === '[') inClass = true;
        else if (text[k] === ']') inClass = false;
        else if (text[k] === '/' && !inClass) break;
        k++;
      }
      if (k < n && text[k] === '/') {
        k++;
        while (k < n && /[a-z]/.test(text[k])) k++;
        code += text.slice(i, k);
        bare += blank(text.slice(i, k));
        prev = 'x';
        i = k;
        continue;
      }
    }
    if (c === '"' || c === "'" || c === '`') {
      let j = i + 1;
      while (j < n && text[j] !== c) {
        if (text[j] === '\\') j++;
        else if (c !== '`' && text[j] === '\n') break;
        j++;
      }
      j = Math.min(j + 1, n);
      const s = text.slice(i, j);
      code += s;
      bare += s.length > 1 ? c + blank(s.slice(1, -1)) + s.at(-1) : s;
      prev = 'x';
      i = j;
      continue;
    }
    code += c;
    bare += c;
    if (!/\s/.test(c)) prev = c;
    i++;
  }
  return { code, bare };
}

function lineOf(text, index) {
  return text.slice(0, index).split('\n').length;
}

function argsOf(bare, open) {
  const args = [];
  let depth = 0;
  let start = open + 1;
  let end = bare.length;
  for (let k = open; k < bare.length; k++) {
    const ch = bare[k];
    if (ch === '(' || ch === '[' || ch === '{') depth++;
    else if (ch === ')' || ch === ']' || ch === '}') {
      depth--;
      if (depth === 0) {
        args.push([start, k]);
        end = k;
        break;
      }
    } else if (ch === ',' && depth === 1) {
      args.push([start, k]);
      start = k + 1;
    }
  }
  return { end, args: args.filter(([a, b]) => bare.slice(a, b).trim() !== '') };
}

function report(ruleId) {
  process.stdout.write(JSON.stringify({ rule_id: ruleId, kind: 'deterministic', findings }));
}
