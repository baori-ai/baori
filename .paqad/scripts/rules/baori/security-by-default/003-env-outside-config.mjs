// @paqad-rule-script
// rule_id: RL-9d1e
// source: docs/instructions/rules/baori/security-by-default.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Reads lines as text, so process.env or env( spelled inside a string or a comment of an app/ or entries/ file is reported too."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const APPLICATION = /(^|\/)(app|entries)\/.*\.ts$/;
const SKIP = /(^|\/)(node_modules|dist)\/|(^|\/)test\/__fixtures__\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\/|^(\.paqad|\.claude|\.codex|\.idea)\//;
const READS = [
  [/\bprocess\.env\b/, 'process.env'],
  [/(?<![.\w])env\(/, 'env()'],
];

for (const file of files) {
  if (!APPLICATION.test(file) || SKIP.test(file)) continue;
  let text;
  try {
    text = readFileSync(join(projectRoot, file), 'utf8');
  } catch (error) {
    if (error.code === 'ENOENT') continue;
    process.stderr.write(`cannot read ${file}: ${error.message}\n`);
    process.exit(2);
  }
  text.split('\n').forEach((line, i) => {
    for (const [pattern, name] of READS) {
      if (!pattern.test(line)) continue;
      findings.push({
        file,
        line: i + 1,
        severity: 'high',
        message: `${file} reads ${name}. Read env keys only in config/connections.ts, and reach the system through this.connection() in the tool.`,
      });
    }
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-9d1e', kind: 'deterministic', findings }));
