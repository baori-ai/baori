// @paqad-rule-script
// rule_id: RL-cc7d
// source: docs/instructions/rules/baori/constitution.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SKIP = /(^|\/)(node_modules|dist)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\/|^(\.paqad|\.claude|\.codex|\.idea)\//;
const REQUIRE = /^\s*require\b/;
for (const file of files) {
  if (SKIP.test(file) || !/(^|\/)go\.mod$/.test(file)) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  text.split('\n').forEach((line, i) => {
    if (!REQUIRE.test(line)) return;
    findings.push({
      file,
      line: i + 1,
      message: `${file} lists a require. Fix: remove it; the runtime uses the standard library only until the DBOS compatibility spike adds the first dependency.`,
      severity: 'high',
    });
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-cc7d', kind: 'deterministic', findings }));
