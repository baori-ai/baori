// @paqad-rule-script
// rule_id: RL-0862
// source: docs/instructions/rules/baori/typescript.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
import { readFileSync } from 'node:fs';
import { builtinModules, createRequire } from 'node:module';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const TS_FILE = /\.(ts|mts|cts|tsx)$/;
const BUILTINS = new Set(builtinModules.filter((name) => !name.startsWith('node:')));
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

function specifiers(source) {
  const found = [];
  const visit = (node) => {
    let spec;
    if ((ts.isImportDeclaration(node) || ts.isExportDeclaration(node)) && node.moduleSpecifier) {
      spec = node.moduleSpecifier;
    } else if (ts.isImportEqualsDeclaration(node) && ts.isExternalModuleReference(node.moduleReference)) {
      spec = node.moduleReference.expression;
    } else if (ts.isCallExpression(node) && node.arguments.length > 0) {
      const callee = node.expression;
      const dynamic = callee.kind === ts.SyntaxKind.ImportKeyword;
      const required = ts.isIdentifier(callee) && callee.text === 'require';
      if (dynamic || required) spec = node.arguments[0];
    } else if (ts.isImportTypeNode(node) && ts.isLiteralTypeNode(node.argument)) {
      spec = node.argument.literal;
    }
    if (spec && ts.isStringLiteralLike(spec)) found.push(spec);
    ts.forEachChild(node, visit);
  };
  visit(source);
  return found;
}

for (const file of files) {
  if (!TS_FILE.test(file) || SKIP.test(file)) continue;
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
  for (const spec of specifiers(source)) {
    if (!BUILTINS.has(spec.text)) continue;
    const { line } = source.getLineAndCharacterOfPosition(spec.getStart(source));
    findings.push({
      file,
      line: line + 1,
      message: `Import of '${spec.text}' without the node: prefix. Fix: import from 'node:${spec.text}'.`,
      severity: 'high',
    });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-0862', kind: 'deterministic', findings }));
