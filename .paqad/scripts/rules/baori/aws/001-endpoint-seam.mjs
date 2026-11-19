// @paqad-rule-script
// rule_id: RL-a3f1
// source: docs/instructions/rules/baori/aws.md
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
// An emulator-only host or port. The real AWS host is built from the region in the drivers/aws seam, never hardcoded.
const EMULATOR = /:4566\b|\bfloci\b|local-data-api|localstack/i;
const MSG =
  'Emulator-only host or port in non-test runtime Go. Fix: reach the AWS host through the runtime/internal/drivers/aws endpoint seam (BAORI_DRIVERS_AWS_ENDPOINT), empty in production; keep emulator endpoints in the gated tests and docker compose.';

const runtimeGo = (file) => /^runtime\/.*\.go$/.test(file) && !/_test\.go$/.test(file);

for (const file of files) {
  if (SKIP.some((re) => re.test(file)) || !runtimeGo(file)) continue;
  let text;
  try {
    text = readFileSync(join(projectRoot, file), 'utf8');
  } catch (error) {
    if (error.code === 'ENOENT') continue;
    process.stderr.write(`cannot read ${file}: ${error.message}\n`);
    process.exit(2);
  }
  text.split('\n').forEach((line, i) => {
    if (EMULATOR.test(line)) findings.push({ file, line: i + 1, message: MSG, severity: 'high' });
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-a3f1', kind: 'deterministic', findings }));
