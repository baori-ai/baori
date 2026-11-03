// @paqad-rule-script
// rule_id: RL-d225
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
  /(^|\/)(node_modules|dist|__fixtures__|\.git|vendor|testdata)\//,
  /^(\.paqad|\.claude|\.codex|\.idea)\//,
  /^(AGENTS|CLAUDE)\.md$/,
  /^docs\/instructions\/rules\/(_shared|coding|content|security)\//,
  /^docs\/instructions\/workflows\//,
];
const SLEEP = /\btime\s*\.\s*Sleep\s*\(/;
const MSG = 'time.Sleep in a test. Fix: run the timing inside testing/synctest and advance the fake clock.';

for (const file of files) {
  if (SKIP.some((re) => re.test(file)) || !file.endsWith('_test.go')) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch { continue; }
  text.split('\n').forEach((line, i) => {
    const code = line.replace(/\/\/.*$/, '');
    if (SLEEP.test(code)) findings.push({ file, line: i + 1, message: MSG, severity: 'high' });
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-d225', kind: 'deterministic', findings }));
