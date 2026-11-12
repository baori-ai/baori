// @paqad-rule-script
// rule_id: RL-2494
// source: docs/instructions/rules/react/components.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Reads packages/view/src/main.tsx, which must call createRoot, and any other script file under packages/view/src that calls createRoot. Each createRoot call needs a second argument; when that argument is written inline it must name onUncaughtError and onCaughtError, and when it is a variable the file must name both somewhere outside comments. hydrateRoot is not checked."
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const MAIN = 'packages/view/src/main.tsx';
const IN_SCOPE = /^packages\/view\/src\/.*\.[jt]sx?$/;
const CALL = /(^|[^\w$.])createRoot\s*\(/g;
const NAMES = ['onUncaughtError', 'onCaughtError'];

for (const file of files) {
  if (!IN_SCOPE.test(file)) continue;
  const text = read(file);
  if (text === null) continue;
  const { code, bare } = scan(text);
  const calls = [...bare.matchAll(CALL)];
  if (calls.length === 0 && file === MAIN) {
    findings.push({ file, line: 1, message: 'main.tsx does not call createRoot. Create the root here with createRoot and pass onUncaughtError and onCaughtError.', severity: 'high' });
  }
  for (const m of calls) {
    const { args } = argsOf(bare, m.index + m[0].length - 1);
    const options = args[1] ? code.slice(args[1][0], args[1][1]).trim() : '';
    const inline = options.startsWith('{');
    const pool = inline ? options : options === '' ? '' : code;
    const missing = NAMES.filter((n) => !new RegExp(`\\b${n}\\b`).test(pool));
    if (missing.length > 0) {
      findings.push({ file, line: lineOf(text, m.index + m[1].length), message: `createRoot is called without ${missing.join(' and ')}. Pass both onUncaughtError and onCaughtError in its options so errors are reported.`, severity: 'high' });
    }
  }
}
report('RL-2494');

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
