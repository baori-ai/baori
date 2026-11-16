// @paqad-rule-script
// rule_id: RL-4d9f
// source: docs/instructions/rules/react/accessibility.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Reads packages/view/test/walk-support.ts only. Finds the AXE_TAGS array literal outside comments and checks that it lists each of the quoted tags wcag2a, wcag2aa, wcag21a, wcag21aa, wcag22aa and best-practice. A list built from other names or spread from another constant is not followed and is reported as missing."
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SUPPORT = 'packages/view/test/walk-support.ts';
const TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa', 'best-practice'];
const LIST = /\bAXE_TAGS\b[^=]*=\s*\[([^\]]*)\]/;

for (const file of files) {
  if (file !== SUPPORT) continue;
  const text = read(file);
  if (text === null) continue;
  const { code, bare } = scan(text);
  const found = LIST.exec(bare);
  if (!found) {
    findings.push({ file, line: 1, message: 'walk-support.ts holds no AXE_TAGS array. Declare AXE_TAGS with wcag2a, wcag2aa, wcag21a, wcag21aa, wcag22aa and best-practice.', severity: 'high' });
    continue;
  }
  const listed = code.slice(found.index, found.index + found[0].length);
  const missing = TAGS.filter((tag) => !new RegExp(`['"\`]${tag}['"\`]`).test(listed));
  if (missing.length > 0) {
    findings.push({ file, line: lineOf(text, found.index), message: `AXE_TAGS is missing ${missing.join(', ')}. List wcag2a, wcag2aa, wcag21a, wcag21aa, wcag22aa and best-practice.`, severity: 'high' });
  }
}
report('RL-4d9f');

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
