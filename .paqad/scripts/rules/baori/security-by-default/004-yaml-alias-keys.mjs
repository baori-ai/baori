// @paqad-rule-script
// rule_id: RL-f250
// source: docs/instructions/rules/baori/security-by-default.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Reports maxAliasCount: -1 and uniqueKeys: false anywhere in the code of a file that imports yaml, without knowing which document the options parse."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const strip = (text) => {
  let out = '';
  let i = 0;
  const n = text.length;
  const blank = (s) => s.replace(/[^\n]/g, ' ');
  while (i < n) {
    const c = text[i];
    const d = text[i + 1];
    if (c === '/' && d === '/') {
      let j = text.indexOf('\n', i);
      if (j === -1) j = n;
      out += blank(text.slice(i, j));
      i = j;
    } else if (c === '/' && d === '*') {
      let j = text.indexOf('*/', i + 2);
      j = j === -1 ? n : j + 2;
      out += blank(text.slice(i, j));
      i = j;
    } else if (c === "'" || c === '"' || c === '`') {
      let j = i + 1;
      let depth = 0;
      while (j < n) {
        if (text[j] === '\\') { j += 2; continue; }
        if (c === '`' && text[j] === '$' && text[j + 1] === '{') { depth++; j += 2; continue; }
        if (c === '`' && depth > 0 && text[j] === '}') { depth--; j++; continue; }
        if (depth === 0 && text[j] === c) break;
        if (c !== '`' && text[j] === '\n') break;
        j++;
      }
      j = Math.min(j + 1, n);
      out += c + blank(text.slice(i + 1, j - 1)) + (j - 1 > i ? text[j - 1] : '');
      i = j;
    } else {
      out += c;
      i++;
    }
  }
  return out;
};

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SOURCE = /\.(ts|tsx|mts|cts|js|mjs|cjs)$/;
const SKIP = /(^|\/)(node_modules|dist)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\//;
const IMPORTS_YAML = /(from\s*|require\(\s*|import\(\s*)['"]yaml['"]/;
const UNSAFE = [
  [/\bmaxAliasCount\s*:\s*-\s*1\b/, 'maxAliasCount: -1 removes the alias limit that stops a billion laughs document'],
  [/\buniqueKeys\s*:\s*false\b/, 'uniqueKeys: false lets a duplicated key silently override an earlier one'],
];

for (const file of files) {
  if (!SOURCE.test(file) || SKIP.test(file)) continue;
  let text;
  try {
    text = readFileSync(join(projectRoot, file), 'utf8');
  } catch (error) {
    if (error.code === 'ENOENT') continue;
    process.stderr.write(`cannot read ${file}: ${error.message}\n`);
    process.exit(2);
  }
  if (!IMPORTS_YAML.test(text)) continue;
  strip(text).split('\n').forEach((line, i) => {
    for (const [pattern, why] of UNSAFE) {
      if (!pattern.test(line)) continue;
      findings.push({ file, line: i + 1, severity: 'high', message: `${file} sets ${why}. Remove the option so agent.yaml and OpenAPI files parse with the yaml defaults.` });
    }
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-f250', kind: 'deterministic', findings }));
