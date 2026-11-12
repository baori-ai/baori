// @paqad-rule-script
// rule_id: RL-759e
// source: docs/instructions/rules/baori/typescript.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Only the root eslint.config file is judged; a react-hooks config added through a shared config package imported from elsewhere is not seen."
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

const RECOMMENDED = /^\s*(?:\??\.\s*flat\s*)?(?:\??\.\s*(recommended\w*)\b|\[\s*['"]((?:flat\/)?recommended[\w-]*)['"]\s*\])/;

for (const file of files) {
  if (!ROOT_ESLINT.test(file)) continue;
  const raw = read(file);
  if (raw === null) continue;
  const code = strip(raw);
  const plugin = importName(code, raw, 'eslint-plugin-react-hooks');
  if (!plugin) {
    findings.push({
      file,
      line: 1,
      severity: 'high',
      message: `${file} does not import eslint-plugin-react-hooks. Import it and add its recommended flat config (reactHooks.configs.flat.recommended) to a config object whose files cover packages/view.`,
    });
    continue;
  }
  const uses = [...code.matchAll(new RegExp(`\\b${plugin.replace(/\$/g, '\\$')}\\s*\\.\\s*configs\\b`, 'g'))]
    .filter((m) => RECOMMENDED.test(raw.slice(m.index + m[0].length, m.index + m[0].length + 60)));
  if (uses.length === 0) {
    findings.push({
      file,
      line: lineAt(raw, code.search(new RegExp(`\\b${plugin}\\b`))),
      severity: 'high',
      message: `${file} imports eslint-plugin-react-hooks but does not use its recommended config. Add ${plugin}.configs.flat.recommended to a config object whose files cover packages/view.`,
    });
    continue;
  }
  const reachesView = uses.some((m) => {
    const object = enclosingObject(code, m.index);
    const globs = object ? filesOf(code, raw, object) : null;
    return globs === null || globs.some((g) => g.startsWith('packages/view/') || g.startsWith('**/'));
  });
  if (reachesView) continue;
  findings.push({
    file,
    line: lineAt(raw, uses[0].index),
    severity: 'high',
    message: `${file} applies the react-hooks recommended config only to files outside packages/view. Add 'packages/view/**/*.{ts,tsx}' to the files of that config object.`,
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-759e', kind: 'deterministic', findings }));
