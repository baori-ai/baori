// @paqad-rule-script
// rule_id: RL-030b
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
const SRC_FILE = /^packages\/([^/]+)\/src\/.+\.(ts|mts|cts|tsx)$/;
const CONFIG_FILE = /^packages\/[^/]+\/src\/(config\.(ts|mts|cts)|config\/[^/]+\.(ts|mts|cts))$/;
const SKIP = /(^|\/)(node_modules|dist|__fixtures__)\//;

function loadTs(root) {
  for (const base of [join(root, 'package.json'), import.meta.url]) {
    try {
      return createRequire(base)('typescript');
    } catch {}
  }
  return null;
}

const ts = loadTs(projectRoot);
const isProcess = (node) => ts.isIdentifier(node) && node.text === 'process';

function envReads(source) {
  const hits = [];
  const visit = (node) => {
    if (ts.isPropertyAccessExpression(node) && isProcess(node.expression) && node.name.text === 'env') {
      hits.push(node);
    } else if (ts.isElementAccessExpression(node) && isProcess(node.expression)) {
      const arg = node.argumentExpression;
      if (ts.isStringLiteralLike(arg) && arg.text === 'env') hits.push(node);
    } else if (ts.isVariableDeclaration(node) && node.initializer && isProcess(node.initializer)) {
      const pattern = node.name;
      const named = (el) => (el.propertyName ?? el.name).getText(source) === 'env';
      if (ts.isObjectBindingPattern(pattern) && pattern.elements.some(named)) hits.push(node);
    } else if (ts.isImportDeclaration(node) && ts.isStringLiteral(node.moduleSpecifier)) {
      const fromProcess = ['process', 'node:process'].includes(node.moduleSpecifier.text);
      const bindings = node.importClause?.namedBindings;
      const named = bindings && ts.isNamedImports(bindings) ? bindings.elements : [];
      if (fromProcess && named.some((el) => (el.propertyName ?? el.name).text === 'env')) hits.push(node);
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
  return hits;
}

for (const file of ts ? files : []) {
  const match = SRC_FILE.exec(file);
  if (!match || SKIP.test(file) || CONFIG_FILE.test(file)) continue;
  let text;
  try {
    text = readFileSync(join(projectRoot, file), 'utf8');
  } catch {
    continue;
  }
  const source = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true);
  for (const node of envReads(source)) {
    const { line } = source.getLineAndCharacterOfPosition(node.getStart(source));
    findings.push({
      file,
      line: line + 1,
      message: `process.env is read in ${file}, outside the package config module. Fix: read it in packages/${match[1]}/src/config.ts and import the value from there.`,
      severity: 'high',
    });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-030b', kind: 'deterministic', findings }));
