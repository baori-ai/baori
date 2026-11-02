// @paqad-rule-script
// rule_id: RL-3a5b
// source: docs/instructions/rules/baori/constitution.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const RE = /\u2014/;
const SKIP_FILE = /(^|\/)(node_modules|dist|\.git|__fixtures__)\//;
const BINARY = /\.(png|jpg|jpeg|gif|webp|ico|pdf|woff2?|ttf|zip|gz|tgz)$/i;
const MSG = 'Em dash found. Use a comma, a colon, parentheses or a new sentence.';
for (const file of files) {
  if (SKIP_FILE.test(file) || BINARY.test(file)) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch { continue; }
  text.split('\n').forEach((line, i) => {
    if (RE.test(line)) findings.push({ file, line: i + 1, message: MSG, severity: 'high' });
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-3a5b', kind: 'deterministic', findings }));
