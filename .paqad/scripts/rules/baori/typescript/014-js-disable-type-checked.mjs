// @paqad-rule-script
// rule_id: RL-9a95
// source: docs/instructions/rules/baori/typescript.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Only the root eslint.config file is judged; file globs are matched with a small glob reader that knows **, *, ? and {a,b}."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];

function read(file) {
  try {
    return readFileSync(join(projectRoot, file), 'utf8');
  } catch (error) {
    if (error.code === 'ENOENT' || error.code === 'EISDIR') return null;
    process.stderr.write(`cannot read ${file}: ${error.message}\n`);
    process.exit(2);
  }
}

function lineOf(text, needle) {
  const idx = text.split('\n').findIndex((l) => l.includes(needle));
  return idx < 0 ? 1 : idx + 1;
}

function strip(text) {
  const blank = (s) => s.replace(/[^\n]/g, ' ');
  const n = text.length;
  let out = '';
  let i = 0;
  while (i < n) {
    const c = text[i];
    const d = text[i + 1];
    if (c === '/' && d === '/') {
      let j = text.indexOf('\n', i);
      if (j < 0) j = n;
      out += blank(text.slice(i, j));
      i = j;
    } else if (c === '/' && d === '*') {
      let j = text.indexOf('*/', i + 2);
      j = j < 0 ? n : j + 2;
      out += blank(text.slice(i, j));
      i = j;
    } else if (c === '"' || c === "'" || c === '`') {
      let j = i + 1;
      while (j < n && text[j] !== c && !(c !== '`' && text[j] === '\n')) j += text[j] === '\\' ? 2 : 1;
      j = Math.min(j, n);
      out += c + blank(text.slice(i + 1, j));
      if (j < n && text[j] === c) {
        out += c;
        j++;
      }
      i = j;
    } else {
      out += c;
      i++;
    }
  }
  return out;
}

function lineAt(text, pos) {
  let line = 1;
  for (let k = 0; k < pos; k++) if (text[k] === '\n') line++;
  return line;
}

const ROOT_ESLINT = /^eslint\.config\.(js|mjs|cjs|ts|mts|cts)$/;

function importName(code, raw, module) {
  const re = /\bimport\s+([^'"]*?)\s*\bfrom\s*(['"])/g;
  let m;
  while ((m = re.exec(code))) {
    const q = m.index + m[0].length - 1;
    const spec = raw.slice(q + 1, raw.indexOf(raw[q], q + 1));
    if (spec !== module) continue;
    const ns = /\*\s+as\s+([A-Za-z_$][\w$]*)/.exec(m[1]);
    if (ns) return ns[1];
    const def = /^([A-Za-z_$][\w$]*)/.exec(m[1].trim());
    if (def) return def[1];
  }
  return null;
}

function enclosingObject(code, pos) {
  const stack = [];
  for (let k = 0; k < pos; k++) {
    if (code[k] === '{') stack.push(k);
    else if (code[k] === '}') stack.pop();
  }
  if (stack.length === 0) return null;
  const open = stack[stack.length - 1];
  let depth = 0;
  for (let k = open; k < code.length; k++) {
    if (code[k] === '{') depth++;
    else if (code[k] === '}' && --depth === 0) return { open, close: k };
  }
  return { open, close: code.length };
}

function filesOf(code, raw, object) {
  const body = code.slice(object.open, object.close);
  const m = /\bfiles\s*:\s*\[/.exec(body);
  if (!m) return null;
  const start = object.open + m.index + m[0].length;
  const end = code.indexOf(']', start);
  return [...raw.slice(start, end < 0 ? object.close : end).matchAll(/(['"`])([^'"`]+)\1/g)].map((x) => x[2]);
}

const SAMPLES = { js: ['a.js', 'packages/x/deep/a.js'], mjs: ['a.mjs', 'scripts/deep/a.mjs'] };

function globToRegex(glob) {
  let re = '';
  for (let i = 0; i < glob.length; i++) {
    const c = glob[i];
    if (c === '*' && glob[i + 1] === '*') {
      re += glob[i + 2] === '/' ? '(?:.*/)?' : '.*';
      i += glob[i + 2] === '/' ? 2 : 1;
    } else if (c === '*') re += '[^/]*';
    else if (c === '?') re += '[^/]';
    else if (c === '{') {
      const end = glob.indexOf('}', i);
      re += `(?:${glob.slice(i + 1, end).split(',').map((p) => p.replace(/[.+^$()|[\]\\]/g, '\\$&')).join('|')})`;
      i = end;
    } else re += c.replace(/[.+^$()|[\]\\]/g, '\\$&');
  }
  return new RegExp(`^${re}$`);
}

for (const file of files) {
  if (!ROOT_ESLINT.test(file)) continue;
  const raw = read(file);
  if (raw === null) continue;
  const code = strip(raw);
  const uses = [...code.matchAll(/\.\s*disableTypeChecked\b/g)];
  if (uses.length === 0) {
    findings.push({
      file,
      line: 1,
      severity: 'high',
      message: `${file} never applies tseslint.configs.disableTypeChecked. Add a config object with files: ['**/*.js', '**/*.mjs'] that extends tseslint.configs.disableTypeChecked.`,
    });
    continue;
  }
  const globs = [];
  for (const m of uses) {
    const object = enclosingObject(code, m.index);
    const scoped = object ? filesOf(code, raw, object) : null;
    if (scoped === null) {
      findings.push({
        file,
        line: lineAt(raw, m.index),
        severity: 'high',
        message: `${file} applies tseslint.configs.disableTypeChecked without a files list, so it turns typed linting off for TypeScript too. Put it in a config object with files: ['**/*.js', '**/*.mjs'].`,
      });
      continue;
    }
    globs.push(...scoped);
  }
  if (globs.length === 0) continue;
  const regexes = globs.filter((g) => !g.startsWith('!')).map(globToRegex);
  for (const [ext, paths] of Object.entries(SAMPLES)) {
    if (paths.every((p) => regexes.some((r) => r.test(p)))) continue;
    findings.push({
      file,
      line: lineAt(raw, uses[0].index),
      severity: 'high',
      message: `${file} applies tseslint.configs.disableTypeChecked but its files do not cover every .${ext} file. Add '**/*.${ext}' to the files of that config object.`,
    });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-9a95', kind: 'deterministic', findings }));
