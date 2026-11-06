// @paqad-rule-script
// rule_id: RL-d225
// source: docs/instructions/rules/baori/go.md
// kind: deterministic
// scope: changed-files
// runtime: node
// false_positive_surface: "Trusts a helper by name: a helper that opens a synctest bubble and then calls its callback outside the bubble passes a real sleep."
import { readdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SKIP = [
  /(^|\/)(node_modules|dist|\.git|vendor|testdata)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\//,
  /^(\.paqad|\.claude|\.codex|\.idea)\//,
  /^(AGENTS|CLAUDE)\.md$/,
  /^docs\/instructions\/rules\/(_shared|coding|content|security)\//,
  /^docs\/instructions\/workflows\//,
];
const SLEEP = /\btime\s*\.\s*Sleep\s*\(/;
const MSG = 'time.Sleep in a test. Fix: run the timing inside testing/synctest and advance the fake clock.';

const stripComment = (line) => line.replace(/\/\/.*$/, '');
const indentOf = (line) => /^\s*/.exec(line)[0].length;
const HELPER_START = /^func\s+([A-Za-z_]\w*)\s*[([]/;
const BUBBLE = /\bsynctest\s*\.\s*Test\s*\(/;

function helpersIn(dir) {
  const helpers = new Set();
  let names;
  try { names = readdirSync(join(projectRoot, dir)); } catch (error) { if (error.code === 'ENOENT') return helpers; process.stderr.write(`cannot read ${dir}: ${error.message}\n`); process.exit(2); }
  for (const name of names.filter((n) => n.endsWith('_test.go'))) {
    let current = null;
    for (const raw of readFileSync(join(projectRoot, dir, name), 'utf8').split('\n')) {
      const line = stripComment(raw);
      const start = HELPER_START.exec(line);
      if (start) current = start[1];
      else if (/^}/.test(line)) current = null;
      if (current && BUBBLE.test(line)) helpers.add(current);
    }
  }
  return helpers;
}

function opensBubble(line, helpers) {
  if (!/\bfunc\s*\(/.test(line) || /^func\b/.test(line)) return false;
  if (BUBBLE.test(line)) return true;
  return [...helpers].some((name) => new RegExp(`(^|[^.\\w])${name}\\s*\\(`).test(line));
}

for (const file of files) {
  if (SKIP.some((re) => re.test(file)) || !file.endsWith('_test.go')) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  const helpers = helpersIn(dirname(file));
  let bubbleIndent = null;
  text.split('\n').forEach((line, i) => {
    const code = stripComment(line);
    const blank = code.trim() === '';
    if (bubbleIndent !== null && !blank && indentOf(code) <= bubbleIndent) bubbleIndent = null;
    const opens = bubbleIndent === null && opensBubble(code, helpers);
    if (opens) bubbleIndent = indentOf(code);
    if (SLEEP.test(code) && bubbleIndent === null) findings.push({ file, line: i + 1, message: MSG, severity: 'high' });
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-d225', kind: 'deterministic', findings }));
