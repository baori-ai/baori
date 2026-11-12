// @paqad-rule-script
// rule_id: RL-b140
// source: docs/instructions/rules/react/components.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Reads script files under packages/view/src, packages/view/test and packages/view/scripts. Flags any import or require of react-dom/test-utils, createRoot, hydrateRoot, render or hydrate imported from bare react-dom, renderToString and the other render-to APIs imported from anywhere but react-dom/server, and a render or hydrate call on ReactDOM or on the name react-dom was imported under. Type-only imports pass."
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const IN_SCOPE = /^packages\/view\/(src|test|scripts)\/.*\.[cm]?[jt]sx?$/;
const IMPORT = /\bimport\s+(type\s+)?([\w$\s{},*]*?)\s*from\s*(['"])([^'"]+)\3/g;
const LOADS = /\b(?:require|import)\s*\(\s*(['"])([^'"]+)\1\s*\)/g;
const ROOT_APIS = new Set(['createRoot', 'hydrateRoot', 'render', 'hydrate']);
const SERVER_APIS = new Set(['renderToString', 'renderToStaticMarkup', 'renderToPipeableStream', 'renderToReadableStream', 'renderToStaticNodeStream']);
const SERVER = /^react-dom\/server(?:\.[\w-]+)?$/;

function named(clause) {
  const braces = /\{([^}]*)\}/.exec(clause);
  if (!braces) return [];
  return braces[1].split(',').map((s) => s.trim()).filter((s) => s && !s.startsWith('type ')).map((s) => s.split(/\s+as\s+/)[0]);
}

function localNames(clause) {
  const outside = clause.replace(/\{[^}]*\}/, '');
  return [...outside.matchAll(/(?:\*\s*as\s+)?([A-Za-z_$][\w$]*)/g)].map((m) => m[1]).filter((n) => n !== 'as');
}

for (const file of files) {
  if (!IN_SCOPE.test(file)) continue;
  const text = read(file);
  if (text === null) continue;
  const { code, bare } = scan(text);
  const add = (index, message) => findings.push({ file, line: lineOf(text, index), message, severity: 'high' });
  const domNames = new Set(['ReactDOM']);
  for (const m of code.matchAll(IMPORT)) {
    if (m[1]) continue;
    const [clause, source] = [m[2], m[4]];
    if (source === 'react-dom/test-utils') add(m.index, 'This imports react-dom/test-utils. Drop it and test through the real page or act from react.');
    if (source === 'react-dom') {
      for (const n of localNames(clause)) domNames.add(n);
      for (const api of named(clause).filter((n) => ROOT_APIS.has(n))) {
        add(m.index, `This imports ${api} from react-dom. Import createRoot and hydrateRoot from react-dom/client, and never use render or hydrate.`);
      }
    }
    for (const api of named(clause).filter((n) => SERVER_APIS.has(n))) {
      if (!SERVER.test(source)) add(m.index, `This imports ${api} from ${source}. Import it from react-dom/server.`);
    }
  }
  for (const m of code.matchAll(LOADS)) {
    if (m[2] === 'react-dom/test-utils') add(m.index, 'This loads react-dom/test-utils. Drop it and test through the real page or act from react.');
  }
  for (const name of domNames) {
    for (const m of bare.matchAll(new RegExp(`(^|[^\\w$.])${name.replace('$', '\\$')}\\s*\\.\\s*(render|hydrate)\\s*\\(`, 'g'))) {
      add(m.index + m[1].length, `${name}.${m[2]} is the removed legacy root API. Use createRoot or hydrateRoot from react-dom/client.`);
    }
  }
}
report('RL-b140');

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
