// @paqad-rule-script
// rule_id: RL-d29d
// source: docs/instructions/rules/react/components.md
// kind: heuristic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Reads .tsx and .jsx files under packages/view/src. Flags a <form> JSX element whose opening tag holds an onSubmit prop, by text; comments and string contents are skipped. A form made with createElement, an onSubmit behind a spread of props, and preventDefault in other handlers are not seen and are left to review."
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const IN_SCOPE = /^packages\/view\/src\/.*\.[jt]sx$/;
const FORM = /<form\b/g;

for (const file of files) {
  if (!IN_SCOPE.test(file)) continue;
  const text = read(file);
  if (text === null) continue;
  const { bare } = scan(text);
  for (const match of bare.matchAll(FORM)) {
    if (/\bonSubmit\s*=/.test(openingTag(bare, match.index))) {
      findings.push({ file, line: lineOf(text, match.index), message: 'This <form> submits through an onSubmit handler. Pass a function to its action prop instead, with useActionState or useFormStatus for pending state.', severity: 'medium' });
    }
  }
}
report('RL-d29d');

function read(file) {
  const path = join(projectRoot, file);
  return existsSync(path) ? readFileSync(path, 'utf8') : null;
}

function openingTag(bare, start) {
  let depth = 0;
  for (let k = start + 1; k < bare.length; k++) {
    const ch = bare[k];
    if (ch === '{') depth++;
    else if (ch === '}') depth--;
    else if (ch === '>' && depth === 0) return bare.slice(start, k);
  }
  return bare.slice(start);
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

function report(ruleId) {
  process.stdout.write(JSON.stringify({ rule_id: ruleId, kind: 'heuristic', findings }));
}
