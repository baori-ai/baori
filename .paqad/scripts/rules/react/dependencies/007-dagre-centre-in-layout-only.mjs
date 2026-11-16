// @paqad-rule-script
// rule_id: RL-d3d8
// source: docs/instructions/rules/react/dependencies.md
// kind: heuristic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Reads .ts and .tsx files under packages/view/src except packages/view/src/diagram/layout.ts. Flags, outside comments and strings, a read of x or y straight off a .node(...) call, and x or y destructured from a .node(...) call. A node value first held in a variable and read later, and a .node method of something other than a dagre graph, are not told apart and are left to review."
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const IN_SCOPE = /^packages\/view\/src\/.*\.tsx?$/;
const LAYOUT = 'packages/view/src/diagram/layout.ts';
const READ = /\.node\s*\([^()]*\)\s*\??\.\s*[xy]\b|\{[^{}]*\b[xy]\b[^{}]*\}\s*=\s*[\w.$]+\s*\.node\s*\(/g;

for (const file of files) {
  if (!IN_SCOPE.test(file) || file === LAYOUT) continue;
  const text = read(file);
  if (text === null) continue;
  const { bare } = scan(text);
  for (const m of bare.matchAll(READ)) {
    findings.push({ file, line: lineOf(text, m.index), message: "This reads a dagre node's x or y, which is its centre. Take positions from the layout in packages/view/src/diagram/layout.ts, which turns the centre into a top-left corner.", severity: 'medium' });
  }
}
report('RL-d3d8');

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
  process.stdout.write(JSON.stringify({ rule_id: ruleId, kind: 'heuristic', findings }));
}
