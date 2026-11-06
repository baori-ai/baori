// @paqad-rule-script
// rule_id: RL-1fea
// source: docs/instructions/rules/baori/typescript.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const FLAGS = [
  'strict',
  'noUncheckedIndexedAccess',
  'exactOptionalPropertyTypes',
  'noImplicitOverride',
  'noFallthroughCasesInSwitch',
  'isolatedModules',
  'verbatimModuleSyntax',
];
const TSCONFIG = /(^|\/)tsconfig[^/]*\.json$/;
const SKIP = /(^|\/)(node_modules|dist)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\/|^(\.paqad|\.claude|\.codex|\.idea)\//;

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

function lineOf(text, flag) {
  const lines = text.split('\n');
  const key = `"${flag}"`;
  const idx = lines.findIndex((l) => l.includes(key));
  return idx < 0 ? 1 : idx + 1;
}

for (const file of files) {
  if (!TSCONFIG.test(file) || SKIP.test(file)) continue;
  let text;
  let config;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  try { config = lenientJson(text); } catch { findings.push({ file, line: 1, severity: 'high', message: `${file} is not valid JSON, so this rule cannot read it. Fix: correct the JSON.` }); continue; }
  const options = (config && typeof config === 'object' && config.compilerOptions) || {};
  for (const flag of FLAGS) {
    if (file === 'tsconfig.base.json' && options[flag] !== true) {
      findings.push({
        file,
        line: lineOf(text, flag in options ? flag : 'compilerOptions'),
        message: `tsconfig.base.json does not set compilerOptions.${flag} to true. Fix: set "${flag}": true under compilerOptions.`,
        severity: 'high',
      });
    } else if (file !== 'tsconfig.base.json' && options[flag] === false) {
      findings.push({
        file,
        line: lineOf(text, flag),
        message: `${file} turns off compilerOptions.${flag}, which tsconfig.base.json turns on. Fix: delete the "${flag}": false line so the base setting applies.`,
        severity: 'high',
      });
    }
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-1fea', kind: 'deterministic', findings }));
