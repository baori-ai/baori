// @paqad-rule-script
// rule_id: RL-ea87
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
  /(^|\/)(node_modules|dist|\.git|vendor)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\//,
  /^(\.paqad|\.claude|\.codex|\.idea)\//,
  /^(AGENTS|CLAUDE)\.md$/,
  /^docs\/instructions\/rules\/(_shared|coding|content|security)\//,
  /^docs\/instructions\/workflows\//,
];
const TOOL = /^\s*tool(\s+\S|\s*\()/;
const MSG =
  'go.mod has a tool directive, which pulls require lines into the module. Fix: delete the tool directive and install the tool outside the module with go install or Homebrew.';

for (const file of files) {
  if (SKIP.some((re) => re.test(file)) || !/(^|\/)go\.mod$/.test(file)) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  text.split('\n').forEach((line, i) => {
    if (TOOL.test(line.replace(/\/\/.*$/, ''))) findings.push({ file, line: i + 1, message: MSG, severity: 'high' });
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-ea87', kind: 'deterministic', findings }));
