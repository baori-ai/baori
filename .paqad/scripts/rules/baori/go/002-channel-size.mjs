// @paqad-rule-script
// rule_id: RL-22dd
// source: docs/instructions/rules/baori/go.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SKIP = [
  /(^|\/)(node_modules|dist|\.git|vendor|testdata)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\//,
  /^(\.paqad|\.claude|\.codex|\.idea)\//,
  /^(AGENTS|CLAUDE)\.md$/,
  /^docs\/instructions\/rules\/(_shared|coding|content|security)\//,
  /^docs\/instructions\/workflows\//,
];
const MAKE_CHAN = /\bmake\s*\(\s*(?:<-\s*)?chan\b/g;
const INT_LITERAL = /^(0[xX][0-9a-fA-F_]+|0[bB][01_]+|0[oO]?[0-7_]+|[1-9][0-9_]*|0)$/;

const lineAt = (text, index) => text.slice(0, index).split('\n').length;
const inComment = (text, index) => {
  const lineStart = text.lastIndexOf('\n', index - 1) + 1;
  return /\/\/|^\s*\*/.test(text.slice(lineStart, index));
};

// Starting right after "make(", return the second top-level argument, or null when there is none.
const sizeArg = (text, start) => {
  let depth = 0;
  let comma = -1;
  for (let i = start; i < text.length; i += 1) {
    const ch = text[i];
    if (ch === '(' || ch === '[' || ch === '{') depth += 1;
    else if (ch === ')' || ch === ']' || ch === '}') {
      if (depth === 0) return comma < 0 ? null : text.slice(comma + 1, i).trim();
      depth -= 1;
    } else if (ch === ',' && depth === 0) {
      if (comma >= 0) return null;
      comma = i;
    }
  }
  return null;
};

const valueOf = (literal) => {
  const s = literal.replace(/_/g, '');
  if (/^0[oO]/.test(s)) return parseInt(s.slice(2), 8);
  if (/^0[0-7]+$/.test(s)) return parseInt(s, 8);
  return Number(s);
};

for (const file of files) {
  if (SKIP.some((re) => re.test(file)) || !file.endsWith('.go')) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  for (const m of text.matchAll(MAKE_CHAN)) {
    if (inComment(text, m.index)) continue;
    const open = text.indexOf('(', m.index);
    const size = sizeArg(text, open + 1);
    if (size === null || !INT_LITERAL.test(size) || valueOf(size) <= 1) continue;
    findings.push({
      file, line: lineAt(text, m.index), severity: 'high',
      message: `Channel buffered with the literal size ${size}. Fix: make it unbuffered or size 1, or use a named constant whose reason is in the module doc.`,
    });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-22dd', kind: 'deterministic', findings }));
