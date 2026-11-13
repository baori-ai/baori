// @paqad-rule-script
// rule_id: RL-63e3
// source: docs/instructions/rules/baori/contract.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "A format list held in a variable and passed by name is accepted only when it is the second argument; a list built elsewhere is not checked against the schemas."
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

const addFormatsCalls = (text) => {
  const names = new Set();
  for (const m of text.matchAll(/import\s+([\w$]+)\s*(?:,\s*\{[^}]*\}\s*)?from\s*['"]ajv-formats(?:\/dist\/index\.js)?['"]/g)) names.add(m[1]);
  for (const m of text.matchAll(/import\s*\*\s*as\s+([\w$]+)\s+from\s*['"]ajv-formats['"]/g)) names.add(m[1]);
  for (const m of text.matchAll(/(?:const|let|var)\s+([\w$]+)\s*=\s*(?:await\s+import|require)\(\s*['"]ajv-formats['"]\s*\)/g)) names.add(m[1]);
  if (names.size === 0) return [];
  const code = strip(text);
  const calls = [];
  for (const name of names) {
    const escaped = name.replace(/\$/g, '\\$');
    const call = new RegExp(`(?<![\\w$.])${escaped}(?:\\.default)?\\s*\\(`, 'g');
    for (const m of code.matchAll(call)) {
      const open = m.index + m[0].length - 1;
      let depth = 0;
      let end = open;
      const cuts = [];
      for (let j = open; j < code.length; j++) {
        const ch = code[j];
        if (ch === '(' || ch === '[' || ch === '{') depth++;
        else if (ch === ')' || ch === ']' || ch === '}') {
          depth--;
          if (depth === 0) { end = j; break; }
        } else if (ch === ',' && depth === 1) cuts.push(j);
      }
      const bounds = [open, ...cuts, end];
      const args = [];
      for (let k = 0; k + 1 < bounds.length; k++) {
        const arg = text.slice(bounds[k] + 1, bounds[k + 1]).trim();
        if (arg !== '') args.push(arg);
      }
      calls.push({ line: code.slice(0, m.index).split('\n').length, args });
    }
  }
  return calls;
};

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SOURCE = /\.(ts|tsx|mts|cts|js|mjs|cjs)$/;
const SKIP = /(^|\/)(node_modules|dist)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\//;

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
  for (const call of addFormatsCalls(text)) {
    const options = call.args[1];
    const listed = options !== undefined && (/^\[/.test(options) || /^[\w$.]+$/.test(options) || /\bformats\s*:/.test(options));
    if (listed) continue;
    findings.push({
      file,
      line: call.line,
      severity: 'high',
      message: `${file} calls addFormats without a format list, so every ajv-formats format is registered. Pass the formats the contract schemas use, for example addFormats(ajv, { mode: 'fast', formats: ['date-time', 'uri'] }).`,
    });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-63e3', kind: 'deterministic', findings }));
