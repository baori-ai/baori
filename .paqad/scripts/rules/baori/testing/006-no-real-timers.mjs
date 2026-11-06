// @paqad-rule-script
// rule_id: RL-7fa3
// source: docs/instructions/rules/baori/testing.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SKIP = [
  /(^|\/)(node_modules|dist|\.git)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\//,
  /^(\.paqad|\.claude|\.codex|\.idea)\//,
  /^(AGENTS|CLAUDE)\.md$/,
  /^docs\/instructions\/rules\/(_shared|coding|content|security)\//,
  /^docs\/instructions\/workflows\//,
];
const TS_TEST = /\.test\.(ts|tsx|mts|cts)$/;
const MOCK_TIMERS = /\bmock\s*\.\s*timers\s*\.\s*enable\s*\(/;
const FIX = 'Fix: enable mock.timers from node:test and advance the fake clock with mock.timers.tick().';
const CHECKS = [
  {
    re: /\bfrom\s+['"](?:node:)?timers\/promises['"]|\b(?:import|require)\s*\(\s*['"](?:node:)?timers\/promises['"]/g,
    message: `Test imports timers/promises, which waits on the real clock. ${FIX}`,
  },
  {
    re: /(?<![\w$.])(?:(?:globalThis|global|window)\s*\.\s*)?(setTimeout|setInterval)\s*\(/g,
    message: (m) => `Test calls ${m[1]} on the real clock. ${FIX}`,
  },
];

const lineAt = (text, index) => text.slice(0, index).split('\n').length;
const inComment = (text, index) => {
  const lineStart = text.lastIndexOf('\n', index - 1) + 1;
  return /(^\s*(\*|\/\*))|\/\//.test(text.slice(lineStart, index));
};

for (const file of files) {
  if (SKIP.some((re) => re.test(file)) || !TS_TEST.test(file)) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  if (MOCK_TIMERS.test(text)) continue;
  for (const { re, message } of CHECKS) {
    for (const m of text.matchAll(re)) {
      if (inComment(text, m.index)) continue;
      findings.push({
        file, line: lineAt(text, m.index), severity: 'high',
        message: typeof message === 'function' ? message(m) : message,
      });
    }
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-7fa3', kind: 'deterministic', findings }));
