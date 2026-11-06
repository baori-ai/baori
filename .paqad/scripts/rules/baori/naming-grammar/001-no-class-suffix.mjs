// @paqad-rule-script
// rule_id: RL-36d9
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
const BASES = ['Tool', 'AiStep', 'CodeStep', 'Approval', 'Notification', 'Event', 'Agent'];
const SUFFIXES = ['Tool', 'Step', 'Approval', 'Notification', 'Event', 'Agent', 'Service', 'Handler', 'Manager', 'Helper', 'Processor', 'Impl'];
const DECL = new RegExp(`class\\s+([A-Z][A-Za-z0-9]*)\\s+extends\\s+(${BASES.join('|')})\\b`);
for (const file of files) {
  if (!FILTER.test(file)) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  text.split('\n').forEach((line, i) => {
    const m = DECL.exec(line);
    if (!m) return;
    const name = m[1];
    const suffix = SUFFIXES.find((s) => name.length > s.length && name.endsWith(s));
    if (suffix) {
      const better = name.slice(0, -suffix.length);
      findings.push({ file, line: i + 1, severity: 'low', message: `Baori names a ${m[2]} by what it does: ${better}, not ${name}. The base class already says what it is.` });
    }
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-36d9', kind: 'heuristic', findings }));
