// @paqad-rule-script
// rule_id: RL-a837
// source: docs/instructions/rules/react/accessibility.md
// kind: heuristic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Reads script files under packages/view/test that call axe.run. Flags, outside comments and strings, an enabled: false option and an exclude key or call, unless one of the three lines above it or its own line holds an owner ruling id D-<26 letters and digits>. An option built elsewhere and spread in is not followed; an enabled: false that is not an axe rule is still flagged in such a file."
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const TEST_DIR = /^packages\/view\/test\/.*\.[cm]?[jt]sx?$/;
const RUN = /\baxe\s*\.\s*run\s*\(/;
const NARROWED = /\benabled\s*:\s*false\b|\bexclude\b\s*[:(]/g;
const RULING = /\bD-[0-9A-Z]{26}\b/;

for (const file of files) {
  if (!TEST_DIR.test(file)) continue;
  const text = read(file);
  if (text === null) continue;
  const { bare } = scan(text);
  if (!RUN.test(bare)) continue;
  const lines = text.split('\n');
  for (const match of bare.matchAll(NARROWED)) {
    const line = lineOf(text, match.index);
    const near = lines.slice(Math.max(0, line - 4), line).join('\n');
    if (RULING.test(near)) continue;
    findings.push({ file, line, message: 'axe.run here turns a rule off or narrows the page with exclude, and no owner ruling is cited beside it. Remove it, or cite the D-<id> ruling on the line or just above.', severity: 'high' });
  }
}
report('RL-a837');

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
