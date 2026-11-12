// @paqad-rule-script
// rule_id: RL-b6a9
// source: docs/instructions/rules/baori/contract.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Any strict: false or strictSchema: false in code of a file that imports ajv is reported, even when the options object is not passed to Ajv."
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
const IMPORTS_AJV = /(from\s*|require\(\s*|import\(\s*)['"]ajv(\/[^'"]*)?['"]/;
const LOOSE = /\b(strict|strictSchema)\s*:\s*false\b/g;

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
  if (!IMPORTS_AJV.test(text)) continue;
  strip(text).split('\n').forEach((line, i) => {
    for (const m of line.matchAll(LOOSE)) {
      findings.push({
        file,
        line: i + 1,
        severity: 'high',
        message: `${file} turns Ajv strict mode off with ${m[1]}: false. Remove it, keep strict mode on, and register each custom keyword with ajv.addKeyword instead.`,
      });
    }
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-b6a9', kind: 'deterministic', findings }));
