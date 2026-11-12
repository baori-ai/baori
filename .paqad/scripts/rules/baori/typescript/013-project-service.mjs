// @paqad-rule-script
// rule_id: RL-de6b
// source: docs/instructions/rules/baori/typescript.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Only the root eslint.config file is judged; any project key in it is read as parserOptions.project."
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

for (const file of files) {
  if (!ROOT_ESLINT.test(file)) continue;
  const raw = read(file);
  if (raw === null) continue;
  const code = strip(raw);
  let legacy = 0;
  for (const m of code.matchAll(/(?<![\w$.])project\s*:/g)) {
    legacy++;
    findings.push({
      file,
      line: lineAt(raw, m.index),
      severity: 'high',
      message: `${file} sets parserOptions.project. Replace it with projectService: true and keep tsconfigRootDir, so typed linting uses the TypeScript project service.`,
    });
  }
  const service = /(?<![\w$.])projectService\s*:\s*(false\b)?/.exec(code);
  if ((service && !service[1]) || (!service && legacy > 0)) continue;
  findings.push({
    file,
    line: service ? lineAt(raw, service.index) : 1,
    severity: 'high',
    message: `${file} does not turn on parserOptions.projectService. Set projectService: true in languageOptions.parserOptions for the TypeScript files.`,
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-de6b', kind: 'deterministic', findings }));
