// @paqad-rule-script
// rule_id: RL-9962
// source: docs/instructions/rules/react/components.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Reads .ts and .tsx files, .d.ts included, under packages/view outside node_modules and dist. Flags a namespace JSX or module JSX declaration that is not inside declare module 'react', 'react/jsx-runtime' or 'react/jsx-dev-runtime'. Braces are counted outside comments and strings, so a stray brace in JSX text can confuse the nesting."
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const IN_SCOPE = /^packages\/view\/.*\.tsx?$/;
const OUT = /(^|\/)(node_modules|dist)\//;
const JSX_NS = /\b(?:namespace|module)\s+JSX\b/g;
const REACT_MODULE = /declare\s+module\s+['"]react(?:\/jsx-runtime|\/jsx-dev-runtime)?['"]\s*$/;

for (const file of files) {
  if (!IN_SCOPE.test(file) || OUT.test(file)) continue;
  const text = read(file);
  if (text === null) continue;
  const { code, bare } = scan(text);
  const hits = [...bare.matchAll(JSX_NS)].map((m) => m.index);
  if (hits.length === 0) continue;
  const stack = [];
  let boundary = 0;
  let next = 0;
  for (let k = 0; k <= bare.length && next < hits.length; k++) {
    if (k === hits[next]) {
      if (!stack.some((header) => REACT_MODULE.test(header))) {
        findings.push({ file, line: lineOf(text, k), message: "JSX types are augmented through the global JSX namespace. Move the augmentation into declare module 'react' { namespace JSX { ... } } so it extends React.JSX.", severity: 'high' });
      }
      next++;
    }
    const ch = bare[k];
    if (ch === '{') {
      stack.push(code.slice(boundary, k).trim());
      boundary = k + 1;
    } else if (ch === '}') {
      stack.pop();
      boundary = k + 1;
    } else if (ch === ';') boundary = k + 1;
  }
}
report('RL-9962');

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
