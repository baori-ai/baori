// @paqad-rule-script
// rule_id: RL-7e2a
// source: docs/instructions/rules/project/standard-schema.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Only packages/baori/src is judged; a type-only import from zod is accepted because it does not load zod at runtime."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SKIP = /(^|\/)(node_modules|dist)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\/|^(\.paqad|\.claude|\.codex|\.idea|\.agents)\//;
const SOURCE = /\.(ts|tsx|mts|cts)$/;

function read(file) {
  try {
    return readFileSync(join(projectRoot, file), 'utf8');
  } catch (error) {
    if (error.code === 'ENOENT') return null;
    process.stderr.write(`cannot read ${file}: ${error.message}\n`);
    process.exit(2);
  }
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

const LIBRARY = /^packages\/baori\/src\/.*\.(ts|tsx|mts|cts)$/;
const ALLOWED = 'zod/v4/core';

function typeOnly(statement) {
  if (/^(import|export)\s+type\b/.test(statement)) return true;
  const braces = /^(?:import|export)\s*\{([^}]*)\}\s*from\b/.exec(statement);
  if (!braces) return false;
  const parts = braces[1].split(',').map((p) => p.trim()).filter(Boolean);
  return parts.length > 0 && parts.every((p) => /^type\s/.test(p));
}

for (const file of files) {
  if (!LIBRARY.test(file) || file.endsWith('.d.ts') || SKIP.test(file)) continue;
  const raw = read(file);
  if (raw === null) continue;
  const code = strip(raw);
  const re = /\b(from|import|require)\s*(\(\s*)?(['"])/g;
  let m;
  while ((m = re.exec(code))) {
    if (m[1] === 'require' && !m[2]) continue;
    const q = m.index + m[0].length - 1;
    const end = raw.indexOf(raw[q], q + 1);
    const spec = raw.slice(q + 1, end);
    if (spec !== 'zod' && !spec.startsWith('zod/')) continue;
    if (spec === ALLOWED) continue;
    if (m[1] === 'from') {
      const head = code.slice(0, m.index);
      const start = Math.max(head.lastIndexOf('import'), head.lastIndexOf('export'));
      if (start >= 0 && typeOnly(code.slice(start, m.index + 4).replace(/\s+/g, ' ').replace(/\s*from$/, ' from'))) continue;
    }
    findings.push({
      file,
      line: lineAt(raw, m.index),
      severity: 'high',
      message: `${file} imports '${spec}' at runtime in Baori library source. Accept the schema through its Standard Schema interface instead, and if Zod-specific code is truly needed import it from 'zod/v4/core'.`,
    });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-7e2a', kind: 'deterministic', findings }));
