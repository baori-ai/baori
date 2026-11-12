// @paqad-rule-script
// rule_id: RL-595d
// source: docs/instructions/rules/react/dependencies.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Reads .ts and .tsx files under packages/view/src that import @dagrejs/dagre, packages/view/src/diagram/layout.ts among them. Flags an interface or type alias whose name starts with Dagre declared in such a file, and any as unknown as cast applied to the name dagre is imported under. A hand-written type under another name, or a cast through an intermediate variable, is not seen."
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const IN_SCOPE = /^packages\/view\/src\/.*\.tsx?$/;
const IMPORT = /\bimport\s+(?!type\b)([\w$\s{},*]*?)\s*from\s*['"]@dagrejs\/dagre['"]/g;
const HANDMADE = /\b(interface|type)\s+(Dagre[\w$]*)\b/g;

for (const file of files) {
  if (!IN_SCOPE.test(file)) continue;
  const text = read(file);
  if (text === null) continue;
  const { code, bare } = scan(text);
  const imports = [...code.matchAll(IMPORT)];
  if (imports.length === 0) continue;
  const names = imports.flatMap((m) => [...m[1].replace(/\{[^}]*\}/, '').matchAll(/(?:\*\s*as\s+)?([A-Za-z_$][\w$]*)/g)].map((n) => n[1]).filter((n) => n !== 'as'));
  for (const m of bare.matchAll(HANDMADE)) {
    findings.push({ file, line: lineOf(text, m.index), message: `${m[2]} is a hand-written type for dagre. Use the Graph and layout types that @dagrejs/dagre ships instead.`, severity: 'high' });
  }
  for (const name of names) {
    for (const m of bare.matchAll(new RegExp(`(^|[^\\w$.])${name.replace('$', '\\$')}\\s+as\\s+unknown\\s+as\\b`, 'g'))) {
      findings.push({ file, line: lineOf(text, m.index + m[1].length), message: `The dagre import ${name} is cast through as unknown as. Call it through its own bundled types with no cast.`, severity: 'high' });
    }
  }
}
report('RL-595d');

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
