// @paqad-rule-script
// rule_id: RL-fc5e
// source: docs/instructions/rules/react/dependencies.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Reads packages/view/package.json and a vite.config file in packages/view or packages/view/src. Flags a package script whose vite command passes --minify esbuild, and in a vite config, outside comments, a rollupOptions or esbuild key and a minify or cssMinify set to 'esbuild'. Options set through a plugin, an environment variable or a config file elsewhere are not seen."
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const MANIFEST = 'packages/view/package.json';
const CONFIG = /^packages\/view\/(?:src\/)?vite\.config\.[cm]?[jt]s$/;
const OLD_KEYS = /\b(rollupOptions|esbuild)\s*:/g;
const OLD_MINIFY = /\b(minify|cssMinify)\s*:\s*['"`]esbuild['"`]/g;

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
      if (segments.some((s) => /\bvite\b/.test(s) && /(^|\s)--(css)?[mM]inify(\s+|=)esbuild\b/.test(s))) {
        const line = text.split('\n').findIndex((l) => l.includes(`"${name}"`)) + 1;
        findings.push({ file, line, message: `The ${name} script asks vite to minify with esbuild. Vite 8 minifies with Oxc and Lightning CSS by default: drop the flag.`, severity: 'high' });
      }
    }
  } else if (CONFIG.test(file)) {
    const text = read(file);
    if (text === null) continue;
    const { code, bare } = scan(text);
    for (const m of bare.matchAll(OLD_KEYS)) {
      findings.push({ file, line: lineOf(text, m.index), message: `This Vite config uses ${m[1]}, a Vite 7 name. Use ${m[1] === 'esbuild' ? 'oxc' : 'build.rolldownOptions'} instead.`, severity: 'high' });
    }
    for (const m of code.matchAll(OLD_MINIFY)) {
      if (bare.slice(m.index, m.index + m[1].length) !== m[1]) continue;
      findings.push({ file, line: lineOf(text, m.index), message: `This Vite config sets ${m[1]} to 'esbuild'. Leave it at Vite 8's default Oxc or Lightning CSS minifier.`, severity: 'high' });
    }
  }
}
report('RL-fc5e');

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
