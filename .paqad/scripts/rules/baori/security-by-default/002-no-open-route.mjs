// @paqad-rule-script
// rule_id: RL-7fc7
// source: docs/instructions/rules/baori/security-by-default.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "A comment or a string in an entries file that spells .public() or by 'none' without registering a route."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const ENTRIES = /(^|\/)entries\/[^/]+\.(ts|mts|js|mjs)$/;
const ALLOWED = /^examples\/acme-shop\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\/|^packages\/baori\/src\//;
const OPEN = [
  ['marks a route .public()', /\.public\(\s*\)/],
  ["gives a group by: 'none'", /\bby\s*:\s*['"`]none['"`]/],
];

for (const file of files) {
  if (!ENTRIES.test(file) || ALLOWED.test(file)) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  text.split('\n').forEach((line, i) => {
    for (const [what, re] of OPEN) {
      if (!re.test(line)) continue;
      findings.push({
        file,
        line: i + 1,
        message: `This entries file ${what}, an open route that takes a call with no key. Fix: remove it and give callers a key with baori key:create.`,
        severity: 'high',
      });
    }
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-7fc7', kind: 'deterministic', findings }));
