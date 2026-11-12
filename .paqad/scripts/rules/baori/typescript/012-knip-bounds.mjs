// @paqad-rule-script
// rule_id: RL-8d62
// source: docs/instructions/rules/baori/typescript.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Only the root knip config is judged; an ignore entry that names one concrete file is taken to be a generated file and accepted, while any glob in ignore is reported."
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

function lenientJson(text) {
  let out = '';
  for (let i = 0; i < text.length; i++) {
    const ch = text[i];
    if (ch === '"') {
      let j = i + 1;
      while (j < text.length && text[j] !== '"') j += text[j] === '\\' ? 2 : 1;
      out += text.slice(i, j + 1);
      i = j;
    } else if (ch === '/' && text[i + 1] === '/') {
      while (i < text.length && text[i] !== '\n') i++;
      out += '\n';
    } else if (ch === '/' && text[i + 1] === '*') {
      const end = text.indexOf('*/', i + 2);
      out += text.slice(i, end < 0 ? text.length : end + 2).replace(/[^\n]/g, ' ');
      i = end < 0 ? text.length : end + 1;
    } else if (ch === ',' && /^\s*[}\]]/.test(text.slice(i + 1))) {
      out += ' ';
    } else {
      out += ch;
    }
  }
  return JSON.parse(out);
}

const ROOT_KNIP = /^\.?knip\.jsonc?$/;
const GLOB = /[*?{}[\]]|\/$/;

function present(value) {
  return (typeof value === 'string' && value !== '') || (Array.isArray(value) && value.length > 0);
}

function lineAfter(text, anchor, needle) {
  const lines = text.split('\n');
  const from = anchor ? Math.max(0, lines.findIndex((l) => l.includes(anchor))) : 0;
  const idx = lines.findIndex((l, i) => i >= from && l.includes(needle));
  return idx < 0 ? from + 1 : idx + 1;
}

function checkIgnore(file, text, ignore, anchor, where) {
  for (const entry of Array.isArray(ignore) ? ignore : typeof ignore === 'string' ? [ignore] : []) {
    if (typeof entry !== 'string' || !GLOB.test(entry)) continue;
    findings.push({
      file,
      line: lineAfter(text, anchor, `"${entry}"`),
      severity: 'medium',
      message: `${file} ignores the pattern ${entry}${where}. Keep ignore for generated files only, such as packages/contract/src/types.ts, and bound the analysis with project and entry patterns instead.`,
    });
  }
}

function checkScope(file, text, scope, anchor, where) {
  for (const key of ['entry', 'project']) {
    if (present(scope?.[key])) continue;
    findings.push({
      file,
      line: lineAfter(text, anchor, anchor ?? '{'),
      severity: 'medium',
      message: `${file} has no ${key} patterns${where}. Add a ${key} list so knip analyses only the files that belong there.`,
    });
  }
}

for (const file of files) {
  if (!ROOT_KNIP.test(file)) continue;
  const text = read(file);
  if (text === null) continue;
  let config;
  try {
    config = lenientJson(text);
  } catch {
    findings.push({ file, line: 1, severity: 'high', message: `${file} is not valid JSON, so this rule cannot read it. Correct the JSON.` });
    continue;
  }
  checkIgnore(file, text, config.ignore, '"ignore":', '');
  const workspaces = config.workspaces && typeof config.workspaces === 'object' ? config.workspaces : null;
  if (!workspaces) {
    checkScope(file, text, config, null, '');
    continue;
  }
  for (const [name, scope] of Object.entries(workspaces)) {
    checkScope(file, text, scope, `"${name}"`, ` for workspace "${name}"`);
    checkIgnore(file, text, scope?.ignore, `"${name}"`, ` in workspace "${name}"`);
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-8d62', kind: 'deterministic', findings }));
