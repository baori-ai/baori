// @paqad-rule-script
// rule_id: RL-d78a
// source: docs/instructions/rules/react/components.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Reads .ts, .tsx, .js and .jsx files under packages/view/src. Flags the word forwardRef in code, so an import, a call, React.forwardRef and a re-export are all found; comments and string contents are skipped. A local name of its own called forwardRef is flagged too, which the rule forbids anyway."
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const IN_SCOPE = /^packages\/view\/src\/.*\.[jt]sx?$/;
const FORWARD_REF = /\bforwardRef\b/g;

for (const file of files) {
  if (!IN_SCOPE.test(file)) continue;
  const text = read(file);
  if (text === null) continue;
  const { bare } = scan(text);
  for (const match of bare.matchAll(FORWARD_REF)) {
    findings.push({ file, line: lineOf(text, match.index), message: 'forwardRef is imported or called. React 19 passes ref as an ordinary prop: take ref in the props and drop forwardRef.', severity: 'high' });
  }
}
report('RL-d78a');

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

function report(ruleId) {
  process.stdout.write(JSON.stringify({ rule_id: ruleId, kind: 'deterministic', findings }));
}
