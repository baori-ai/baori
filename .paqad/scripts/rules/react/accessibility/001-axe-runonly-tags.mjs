// @paqad-rule-script
// rule_id: RL-1642
// source: docs/instructions/rules/react/accessibility.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Reads packages/view/test/walk-support.ts, packages/view/test/walk.test.ts and any other file under packages/view/test that calls axe.run. A file that calls axe.run must hold runOnly and each of the quoted tags wcag2a, wcag2aa, wcag21a, wcag21aa, wcag22aa and best-practice somewhere outside comments; it does not prove they reach that call. walk-support.ts must call axe.run, and walk.test.ts must import a helper whose name holds axe from ./walk-support and call it. Whether the walk runs both themes is not checked."
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SUPPORT = 'packages/view/test/walk-support.ts';
const WALK = 'packages/view/test/walk.test.ts';
const TEST_DIR = /^packages\/view\/test\/.*\.[cm]?[jt]sx?$/;
const RUN = /\baxe\s*\.\s*run\s*\(/;
const TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa', 'best-practice'];

for (const file of files) {
  if (!TEST_DIR.test(file)) continue;
  const text = read(file);
  if (text === null) continue;
  const { code, bare } = scan(text);
  const run = RUN.exec(bare);
  if (run) {
    const missing = TAGS.filter((tag) => !new RegExp(`['"\`]${tag}['"\`]`).test(code));
    if (!/\brunOnly\b/.test(code) || missing.length > 0) {
      const what = missing.length > 0 ? missing.join(', ') : 'an explicit runOnly option';
      findings.push({ file, line: lineOf(text, run.index), message: `axe.run here is missing ${what}. Pass runOnly with the tags wcag2a, wcag2aa, wcag21a, wcag21aa, wcag22aa and best-practice.`, severity: 'high' });
    }
  } else if (file === SUPPORT) {
    findings.push({ file, line: 1, message: 'walk-support.ts does not call axe.run. Keep the axe helper here and have it call axe.run with runOnly set to wcag2a, wcag2aa, wcag21a, wcag21aa, wcag22aa and best-practice.', severity: 'high' });
  }
  if (file === WALK) {
    const imports = [...code.matchAll(/\bimport\s+(?:type\s+)?\{([^}]*)\}\s*from\s*['"]\.\/walk-support(?:\.js|\.ts)?['"]/g)];
    const names = imports.flatMap((m) => m[1].split(',').map((s) => s.trim().split(/\s+as\s+/).at(-1)).filter((s) => /axe/i.test(s)));
    const called = names.some((name) => new RegExp(`\\b${name}\\s*\\(`).test(bare));
    if (!called) {
      findings.push({ file, line: 1, message: 'walk.test.ts does not run the axe helper from walk-support.ts. Import it and call it on the real page in both themes.', severity: 'high' });
    }
  }
}
report('RL-1642');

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
