// @paqad-rule-script
// rule_id: RL-c6bf
// source: docs/instructions/rules/baori/naming-grammar.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const FILTER = /\.(ts|tsx|mts)$/;
const SKIP_PATH = /(^|\/)(packages\/contract|node_modules|dist)\//;
// a flow modifier that takes time, called with a duration string: .within('2d'), .after("5 minutes"), .wait('30m'), .for('1h'), .upTo('2d')
const RE = /\.(within|after|wait|for|upTo|remindAfter|escalateAfter|timeout)\(\s*['"`]\s*\d+\s*(ms|s|m|h|d|w|minutes?|hours?|days?|weeks?)\s*['"`]/;
for (const file of files) {
  if (!FILTER.test(file) || SKIP_PATH.test(file)) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  text.split('\n').forEach((line, i) => {
    const m = RE.exec(line);
    if (m) findings.push({ file, line: i + 1, severity: 'medium', message: `Durations in a flow use the time verbs (.${m[1]}Days(2), .${m[1]}Minutes(30)), not a string. Duration strings belong in agent.yaml only.` });
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-c6bf', kind: 'deterministic', findings }));
