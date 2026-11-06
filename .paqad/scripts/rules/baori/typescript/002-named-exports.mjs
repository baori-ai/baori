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
const AGENT_FILE = /(?:^|\/)agents\/([^/]+)\/([^/]+)\.ts$/;
const pascalCase = (name) =>
  name
    .replace(/([a-z0-9])([A-Z])/g, '$1 $2')
    .split(/[-_.\s]+/)
    .filter(Boolean)
    .map((word) => word.charAt(0).toUpperCase() + word.slice(1).toLowerCase())
    .join('');
const isAgentClassFile = (file) => {
  const found = AGENT_FILE.exec(file);
  return found !== null && found[2] === pascalCase(found[1]);
};
const SKIP = new RegExp(
  '(^|/)(node_modules|dist)/|^\\.paqad/scripts/rules/.*/__fixtures__/|^(\\.paqad|\\.claude|\\.codex|\\.idea)/' +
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
if (!ts) {
  process.stderr.write('typescript cannot be loaded, so this rule cannot judge any file. Fix: run npm install.\n');
  process.exit(2);
}

function isDefaultExport(node) {
  if (ts.isExportAssignment(node)) return !node.isExportEquals;
  if (ts.isExportDeclaration(node)) {
    const clause = node.exportClause;
    return Boolean(clause && ts.isNamedExports(clause) && clause.elements.some((el) => el.name.text === 'default'));
  }
  const modifiers = ts.canHaveModifiers(node) ? (ts.getModifiers(node) ?? []) : [];
  return modifiers.some((m) => m.kind === ts.SyntaxKind.DefaultKeyword);
}

for (const file of files) {
  if (!TS_FILE.test(file) || SKIP.test(file) || isAgentClassFile(file)) continue;
  let text;
  try {
    text = readFileSync(join(projectRoot, file), 'utf8');
  } catch (error) {
    if (error.code === 'ENOENT') continue;
    process.stderr.write(`cannot read ${file}: ${error.message}\n`);
    process.exit(2);
  }
  const source = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true);
  if (source.parseDiagnostics.length > 0) {
    findings.push({ file, line: 1, severity: 'high', message: `${file} does not parse, so this rule cannot read it. Fix: correct the syntax.` });
    continue;
  }
  for (const node of source.statements.filter(isDefaultExport)) {
    const { line } = source.getLineAndCharacterOfPosition(node.getStart(source));
    findings.push({
      file,
      line: line + 1,
      message: `Default export in ${file}; only the class file named the PascalCase of its agent folder (agents/refund/Refund.ts) may default-export. Fix: export the value by name (export const, export function or export class) and import it by that name.`,
      severity: 'high',
    });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-c244', kind: 'deterministic', findings }));
