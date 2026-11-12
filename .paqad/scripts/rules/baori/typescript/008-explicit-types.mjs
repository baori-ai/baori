// @paqad-rule-script
// rule_id: RL-6cf7
// source: docs/instructions/rules/baori/typescript.md
// kind: deterministic
// scope: changed-files
// runtime: node
// false_positive_surface: "Only tsconfig files at the repository root are judged; a solution config with files: [] and no include compiles nothing and is skipped; types inherited through a package extends are not followed."
import { readFileSync } from 'node:fs';
import { join, posix } from 'node:path';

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

const ROOT_TSCONFIG = /^tsconfig[^/]*\.json$/;

function parse(file) {
  const text = read(file);
  if (text === null) return null;
  try {
    return { text, config: lenientJson(text) };
  } catch {
    return { text, config: null };
  }
}

function declaredTypes(file, config, seen) {
  const options = config?.compilerOptions;
  if (options && Array.isArray(options.types)) return options.types;
  const parents = Array.isArray(config?.extends) ? config.extends : [config?.extends];
  for (const parent of parents.slice().reverse()) {
    if (typeof parent !== 'string' || !parent.startsWith('.')) continue;
    const target = posix.normalize(posix.join(posix.dirname(file), parent.endsWith('.json') ? parent : `${parent}.json`));
    if (seen.has(target)) continue;
    seen.add(target);
    const loaded = parse(target);
    if (!loaded?.config) continue;
    const found = declaredTypes(target, loaded.config, seen);
    if (found) return found;
  }
  return null;
}

for (const file of files) {
  if (!ROOT_TSCONFIG.test(file)) continue;
  const loaded = parse(file);
  if (loaded === null) continue;
  const { text, config } = loaded;
  if (config === null) {
    findings.push({ file, line: 1, severity: 'high', message: `${file} is not valid JSON, so this rule cannot read it. Correct the JSON.` });
    continue;
  }
  const solution = Array.isArray(config.files) && config.files.length === 0 && config.include === undefined;
  if (solution) continue;
  if (declaredTypes(file, config, new Set([file]))) continue;
  findings.push({
    file,
    line: lineOf(text, '"compilerOptions"'),
    severity: 'high',
    message: `${file} does not set compilerOptions.types, so TypeScript loads every @types package it finds. Set "types" under compilerOptions to the packages this config needs, for example ["node"].`,
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-6cf7', kind: 'deterministic', findings }));
