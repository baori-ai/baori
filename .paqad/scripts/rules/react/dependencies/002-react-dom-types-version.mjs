// @paqad-rule-script
// rule_id: RL-de62
// source: docs/instructions/rules/react/dependencies.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Reads the root package.json and packages/view/package.json. Within one file, the major.minor of @types/react-dom must equal that of @types/react and of react-dom wherever both are listed, across dependencies, devDependencies, peerDependencies and optionalDependencies. A range prefix such as ^ or ~ is ignored; a range that is not a plain version (a tag, *, x, a workspace or a URL) is skipped. Versions split across the two files and the lockfile are not compared."
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const IN_SCOPE = new Set(['package.json', 'packages/view/package.json']);
const GROUPS = ['dependencies', 'devDependencies', 'peerDependencies', 'optionalDependencies'];

function majorMinor(range) {
  const m = /^[\^~>=v\s]*(\d+)\.(\d+)\b/.exec(range ?? '');
  return m ? `${m[1]}.${m[2]}` : null;
}

for (const file of files) {
  if (!IN_SCOPE.has(file)) continue;
  const text = read(file);
  if (text === null) continue;
  let manifest;
  try {
    manifest = JSON.parse(text);
  } catch {
    continue;
  }
  const version = (name) => GROUPS.map((g) => manifest[g]?.[name]).find((v) => typeof v === 'string');
  const typesDom = majorMinor(version('@types/react-dom'));
  if (typesDom === null) continue;
  const line = text.split('\n').findIndex((l) => l.includes('"@types/react-dom"')) + 1;
  for (const other of ['@types/react', 'react-dom']) {
    const theirs = majorMinor(version(other));
    if (theirs !== null && theirs !== typesDom) {
      findings.push({ file, line, message: `@types/react-dom is on ${typesDom} but ${other} is on ${theirs}. Move @types/react-dom, @types/react and react-dom to the same major.minor.`, severity: 'high' });
    }
  }
}
report('RL-de62');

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
