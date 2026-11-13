// @paqad-rule-script
// rule_id: RL-dfe9
// source: docs/instructions/rules/baori/code-shape.md
// kind: heuristic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "A class extending a same-named class not imported from Baori is a finding too, because the script reads one file's text and does not resolve the import. A comment-only line such as // class Old extends Tool is a finding too, because the script does not strip comments. It misses a generic class such as class G<T> extends Tool, and a class written across several lines."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const FILTER = /\.ts$/;
const BASES = ['Tool', 'AiStep', 'CodeStep', 'Approval', 'Notification', 'Event', 'Agent', 'Memory', 'Knowledge'];
const DECL = new RegExp(`\\bclass(?:\\s+[A-Za-z_$][\\w$]*)?\\s+extends\\s+(${BASES.join('|')})\\b`);
const SKIP = new RegExp('(^|/)(node_modules|dist)/|^(\\.paqad|\\.claude|\\.codex|\\.idea)/');
const EXEMPT_FIRST = new Set(['packages', 'runtime']);
const EXEMPT_ANY = new Set(['app', 'fixtures', '__fixtures__']);

const isExempt = (file) => {
  const parts = file.split('/').slice(0, -1);
  return EXEMPT_FIRST.has(parts[0]) || parts.some((part) => EXEMPT_ANY.has(part));
};

for (const file of files) {
  if (!FILTER.test(file) || SKIP.test(file) || isExempt(file)) continue;
  let text;
  try {
    text = readFileSync(join(projectRoot, file), 'utf8');
  } catch (error) {
    if (error.code === 'ENOENT') continue;
    process.stderr.write(`cannot read ${file}: ${error.message}\n`);
    process.exit(2);
  }
  text.split('\n').forEach((line, i) => {
    const found = DECL.exec(line);
    if (!found) return;
    findings.push({
      file,
      line: i + 1,
      severity: 'high',
      message: `${file} declares a class extending ${found[1]} outside app/. Fix: move it under app/ or app/<module>/, into the kind folder it belongs to; a test's helper class goes in a fixtures folder.`,
    });
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-dfe9', kind: 'heuristic', findings }));
