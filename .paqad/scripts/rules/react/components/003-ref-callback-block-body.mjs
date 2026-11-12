// @paqad-rule-script
// rule_id: RL-b455
// source: docs/instructions/rules/react/components.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Reads .tsx and .jsx files under packages/view/src and packages/view/test. Flags an arrow function written inline as a JSX ref prop whose body is an expression rather than a block. A ref callback made by a helper, held in a variable or passed through useCallback is not followed."
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const IN_SCOPE = /^packages\/view\/(src|test)\/.*\.[jt]sx$/;
const PROP = /(?<=\s)ref\s*=\s*\{\s*/g;
const PARAMS = /^(?:async\s+)?(?:\((?:[^()]|\([^()]*\))*\)|[A-Za-z_$][\w$]*)\s*/;

function bodyStart(bare, from) {
  const params = PARAMS.exec(bare.slice(from, from + 400));
  if (!params) return -1;
  let k = from + params[0].length;
  if (bare.startsWith('=>', k)) return k + 2;
  if (bare[k] !== ':') return -1;
  let depth = 0;
  for (k++; k < bare.length && k < from + 400; k++) {
    if (bare.startsWith('=>', k)) {
      if (depth === 0) return k + 2;
      k++;
    } else if ('([{<'.includes(bare[k])) depth++;
    else if (')]}>'.includes(bare[k])) {
      depth--;
      if (depth < 0) return -1;
    }
  }
  return -1;
}

for (const file of files) {
  if (!IN_SCOPE.test(file)) continue;
  const text = read(file);
  if (text === null) continue;
  const { bare } = scan(text);
  for (const match of bare.matchAll(PROP)) {
    let k = bodyStart(bare, match.index + match[0].length);
    if (k < 0) continue;
    while (/\s/.test(bare[k] ?? '')) k++;
    if (bare[k] !== '{') {
      findings.push({ file, line: lineOf(text, match.index), message: 'This ref callback returns its body implicitly. Give it a block body that returns nothing or a cleanup function.', severity: 'high' });
    }
  }
}
report('RL-b455');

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
