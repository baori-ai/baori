// @paqad-rule-script
// rule_id: RL-9062
// source: docs/instructions/rules/baori/testing.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Recognises the page object only by its name: page, or a name ending in Page such as otherPage. A page held under another name is not checked."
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
const PAGE_TEST = /(^|\/)(test|tests)\/.*\.(ts|tsx|mts|js|mjs)$|\.(test|spec)\.(ts|tsx|mts|js|mjs)$/;
const SKIP = /(^|\/)(node_modules|dist)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\//;
const IMPORTS_PLAYWRIGHT = /(from\s*|require\(\s*|import\(\s*)['"](playwright|playwright-core|@playwright\/test)['"]/;
const CALL = /(?<![\w$])((?:this\.)?(?:page|[\w$]+Page))\.(click|fill|type|hover|press|check)\s*\(/g;
const advice = (file, page, method) => `${file} calls ${page}.${method}(). Act through a locator instead, for example ${page}.locator(selector).${method === 'type' ? 'fill' : method}(...).`;

for (const file of files) {
  if (!PAGE_TEST.test(file) || SKIP.test(file)) continue;
  let text;
  try {
    text = readFileSync(join(projectRoot, file), 'utf8');
  } catch (error) {
    if (error.code === 'ENOENT') continue;
    process.stderr.write(`cannot read ${file}: ${error.message}\n`);
    process.exit(2);
  }
  if (!IMPORTS_PLAYWRIGHT.test(text)) continue;
  strip(text).split('\n').forEach((line, i) => {
    for (const m of line.matchAll(CALL)) {
      findings.push({ file, line: i + 1, severity: 'medium', message: advice(file, m[1], m[2]) });
    }
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-9062', kind: 'deterministic', findings }));
