// @paqad-rule-script
// rule_id: RL-a01a
// source: docs/instructions/rules/coding/stacks/react/conventions.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Reads every .ts and .tsx file outside node_modules, dist and .paqad, except .d.ts files. Flags a useEffect or React.useEffect call with no second argument or with undefined as it, and any eslint-disable comment that names react-hooks/exhaustive-deps. Whether the array lists every reactive value is not checked here: the exhaustive-deps lint rule owns that. An Effect hook under another name or alias is not seen."
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const IN_SCOPE = /\.tsx?$/;
const OUT = /(^|\/)(node_modules|dist)\/|^\.paqad\/|\.d\.ts$/;
const CALL = /(^|[^\w$.])((?:React\s*\.\s*)?useEffect)\s*\(/g;
const DISABLE = /eslint-disable[\w-]*[^\n]*react-hooks\/exhaustive-deps/;

for (const file of files) {
  if (!IN_SCOPE.test(file) || OUT.test(file)) continue;
  const text = read(file);
  if (text === null) continue;
  const { bare } = scan(text);
  for (const match of bare.matchAll(CALL)) {
    const start = match.index + match[1].length;
    if (/function\s*$/.test(bare.slice(Math.max(0, start - 20), start))) continue;
    const open = match.index + match[0].length - 1;
    const { args } = argsOf(bare, open);
    const deps = args[1] ? text.slice(args[1][0], args[1][1]).trim() : '';
    if (deps === '' || deps === 'undefined') {
      findings.push({ file, line: lineOf(text, start), message: 'This useEffect has no dependency array. Pass an array listing every reactive value the Effect reads as its second argument.', severity: 'high' });
    }
  }
  text.split('\n').forEach((line, i) => {
    if (DISABLE.test(line)) {
      findings.push({ file, line: i + 1, message: 'This comment disables react-hooks/exhaustive-deps. Remove it, list the missing dependency, and move event-like logic the Effect reads into useEffectEvent.', severity: 'high' });
    }
  });
}
report('RL-a01a');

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
