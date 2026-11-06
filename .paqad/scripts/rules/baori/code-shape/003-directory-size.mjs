// @paqad-rule-script
// rule_id: RL-382b
// source: docs/instructions/rules/baori/code-shape.md
// kind: deterministic
// scope: whole-tree
// runtime: node
// false_positive_surface: "Counts the source files on disk in each directory of a listed file, so an untracked .ts or .go file in that directory counts too."
import { readdirSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const LIMIT = 12;
const SOURCE = /\.(ts|mts|cts|tsx|go)$/;
const NOT_COUNTED = /(\.d\.ts|\.(test|spec)\.(ts|mts|cts|tsx)|_test\.go)$/;
const SKIP = new RegExp(
  '(^|/)(node_modules|dist|vendor)/|^\\.paqad/scripts/rules/.*/__fixtures__/|^(\\.paqad|\\.claude|\\.codex|\\.idea)/' +
    '|^docs/instructions/(rules/(_shared|coding|content|security)|workflows)/',
);
const HEADER = /^\s*(\/\*[^]*?\*\/|(\/\/[^\n]*\n?)+)/;

function isGenerated(path) {
  try {
    const head = HEADER.exec(readFileSync(path, 'utf8').slice(0, 600))?.[0] ?? '';
    return /generated/i.test(head) && /do not edit/i.test(head);
  } catch (error) {
    if (error.code === 'ENOENT') return false;
    process.stderr.write(`cannot read ${path}: ${error.message}\n`);
    process.exit(2);
  }
}

function countSources(dir) {
  let entries;
  try {
    entries = readdirSync(join(projectRoot, dir), { withFileTypes: true });
  } catch (error) {
    if (error.code === 'ENOENT') return 0;
    process.stderr.write(`cannot read ${dir}: ${error.message}\n`);
    process.exit(2);
  }
  return entries.filter(
    (e) =>
      e.isFile() &&
      SOURCE.test(e.name) &&
      !NOT_COUNTED.test(e.name) &&
      !isGenerated(join(projectRoot, dir, e.name)),
  ).length;
}

const byDir = new Map();
for (const file of [...files].sort()) {
  if (!SOURCE.test(file) || SKIP.test(file)) continue;
  const dir = dirname(file);
  if (!byDir.has(dir)) byDir.set(dir, file);
}
for (const [dir, file] of byDir) {
  const count = countSources(dir);
  if (count <= LIMIT) continue;
  const where = dir === '.' ? 'The repository root' : `Directory ${dir}`;
  findings.push({
    file,
    message: `${where} holds ${count} source files, more than ${LIMIT}. Fix: split it into sub-directories by concern so each holds at most ${LIMIT}.`,
    severity: 'high',
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-382b', kind: 'deterministic', findings }));
