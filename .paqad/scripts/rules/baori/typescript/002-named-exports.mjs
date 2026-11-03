// @paqad-rule-script
// rule_id: RL-c244
// source: docs/instructions/rules/baori/typescript.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const TS_FILE = /\.(ts|mts|cts|tsx)$/;
const AGENT_ENTRY = /(^|\/)agents\/[^/]+\/agent\.ts$/;
const SKIP = new RegExp(
  '(^|/)(node_modules|dist|__fixtures__)/|^(\\.paqad|\\.claude|\\.codex|\\.idea)/' +
    '|^docs/instructions/(rules/(_shared|coding|content|security)|workflows)/',
);

function loadTs(root) {
  for (const base of [join(root, 'package.json'), import.meta.url]) {
    try {
      return createRequire(base)('typescript');
    } catch {}
  }
  return null;
}

const ts = loadTs(projectRoot);

function isDefaultExport(node) {
  if (ts.isExportAssignment(node)) return !node.isExportEquals;
  if (ts.isExportDeclaration(node)) {
    const clause = node.exportClause;
    return Boolean(clause && ts.isNamedExports(clause) && clause.elements.some((el) => el.name.text === 'default'));
  }
  const modifiers = ts.canHaveModifiers(node) ? (ts.getModifiers(node) ?? []) : [];
  return modifiers.some((m) => m.kind === ts.SyntaxKind.DefaultKeyword);
}

for (const file of ts ? files : []) {
  if (!TS_FILE.test(file) || SKIP.test(file) || AGENT_ENTRY.test(file)) continue;
  let text;
  try {
    text = readFileSync(join(projectRoot, file), 'utf8');
  } catch {
    continue;
  }
  const source = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true);
  for (const node of source.statements.filter(isDefaultExport)) {
    const { line } = source.getLineAndCharacterOfPosition(node.getStart(source));
    findings.push({
      file,
      line: line + 1,
      message: `Default export in ${file}; only agents/<name>/agent.ts may default-export. Fix: export the value by name (export const, export function or export class) and import it by that name.`,
      severity: 'high',
    });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-c244', kind: 'deterministic', findings }));
