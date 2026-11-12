// @paqad-rule-script
// rule_id: RL-d3a8
// source: docs/instructions/rules/react/dependencies.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Reads packages/view/package.json and a vite.config file in packages/view or packages/view/src. Flags a package script whose vite command passes --target, and a target key inside the build block of a vite config. A target set through a Vite plugin, an environment variable or a config file elsewhere is not seen."
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const MANIFEST = 'packages/view/package.json';
const CONFIG = /^packages\/view\/(?:src\/)?vite\.config\.[cm]?[jt]s$/;

for (const file of files) {
  if (file === MANIFEST) {
    const text = read(file);
    if (text === null) continue;
    let manifest;
    try {
      manifest = JSON.parse(text);
    } catch {
      continue;
    }
    for (const [name, command] of Object.entries(manifest.scripts ?? {})) {
      const segments = String(command).split(/&&|\|\||;/);
      if (segments.some((s) => /\bvite\b/.test(s) && /(^|\s)--target(\s|=|$)/.test(s))) {
        const line = text.split('\n').findIndex((l) => l.includes(`"${name}"`)) + 1;
        findings.push({ file, line, message: `The ${name} script passes --target to vite. Remove --target so the build keeps Vite's baseline-widely-available default.`, severity: 'high' });
      }
    }
  } else if (CONFIG.test(file)) {
    const text = read(file);
    if (text === null) continue;
    const { bare } = scan(text);
    for (const m of bare.matchAll(/\bbuild\s*:\s*\{/g)) {
      const open = m.index + m[0].length - 1;
      const { end } = argsOf(bare, open);
      const body = bare.slice(open, end);
      const target = /\btarget\s*:/.exec(body);
      if (target) {
        findings.push({ file, line: lineOf(text, open + target.index), message: 'This Vite config sets build.target. Remove it so the build keeps Vite\'s baseline-widely-available default.', severity: 'high' });
      }
    }
  }
}
report('RL-d3a8');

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
