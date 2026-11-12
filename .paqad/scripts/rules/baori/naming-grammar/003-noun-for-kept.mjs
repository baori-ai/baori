// @paqad-rule-script
// rule_id: RL-475f
// source: docs/instructions/rules/baori/naming-grammar.md
// kind: heuristic
// scope: changed-files
// runtime: node
// per_file: true
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const FILTER = /\.(ts|tsx|mts)$/;
const DECL = /class\s+([A-Z][A-Za-z0-9]*)\s+extends\s+(Memory|Knowledge)\b/;
for (const file of files) {
  if (!FILTER.test(file)) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  text.split('\n').forEach((line, i) => {
    const m = DECL.exec(line);
    if (!m) return;
    const name = m[1];
    const suffix = ['Memory', 'Knowledge'].find((s) => name.length > s.length && name.endsWith(s));
    if (suffix) {
      findings.push({ file, line: i + 1, severity: 'high', message: `A ${m[2]} is named as a noun for what is kept, such as CustomerNotes or Policies: ${name} ends in ${suffix}.` });
    }
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-475f', kind: 'heuristic', findings }));
