// @paqad-rule-script
// rule_id: RL-dd44
// source: docs/instructions/rules/react/styling.md
// kind: deterministic
// scope: changed-files
// runtime: node
// false_positive_surface: "Reads style props in JSX, createElement and cloneElement, and flags any spread of props it cannot read, on a component too. An element's style set from code, element.style.color = x, is not seen. document.createElement is not React's and is left alone."
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const ts = loadTypescript(projectRoot);
if (!ts) {
  process.stderr.write('typescript cannot be loaded\n');
  process.exit(2);
}
const IN_SCOPE = /^packages\/view\/src\/.*\.(tsx|jsx|ts|js|mjs)$/;
const MAKERS = new Set(['createElement', 'cloneElement']);
const lineAt = (source, node) => source.getLineAndCharacterOfPosition(node.getStart(source)).line + 1;
const add = (file, line, what) =>
  findings.push({
    file,
    line,
    message: `Style prop ${what}. Fix: a style prop holds transform and nothing else; everything else comes from tokens.css through a class.`,
    severity: 'high',
  });

function judge(file, line, value) {
  if (!value || !ts.isObjectLiteralExpression(value)) {
    add(file, line, 'that cannot be read statically');
    return;
  }
  if (value.properties.length === 0) add(file, line, 'with no transform');
  for (const property of value.properties) {
    if (ts.isSpreadAssignment(property)) add(file, line, 'with a spread that cannot be read statically');
    else if (!property.name || ts.isComputedPropertyName(property.name)) add(file, line, 'with a computed key');
    else if (property.name.text !== 'transform') add(file, line, `holding '${property.name.text}'`);
  }
}

function judgeProps(file, line, props) {
  for (const property of props.properties) {
    if (ts.isSpreadAssignment(property)) {
      if (ts.isObjectLiteralExpression(property.expression)) judgeProps(file, line, property.expression);
      else add(file, line, 'hidden in a spread that cannot be read statically');
    } else if (!property.name || ts.isComputedPropertyName(property.name)) {
      add(file, line, 'hidden behind a computed key');
    } else if (property.name.text === 'style') {
      judge(file, line, ts.isPropertyAssignment(property) ? property.initializer : null);
    }
  }
}

function makerNames(source) {
  const names = new Set(MAKERS);
  for (const statement of source.statements) {
    const bindings = ts.isImportDeclaration(statement) ? statement.importClause?.namedBindings : null;
    if (!bindings || !ts.isNamedImports(bindings)) continue;
    for (const el of bindings.elements) {
      if (el.propertyName && MAKERS.has(el.propertyName.text)) names.add(el.name.text);
    }
  }
  return names;
}

function propsOfMaker(node, names) {
  if (!ts.isCallExpression(node)) return null;
  const callee = node.expression;
  const isMaker = ts.isIdentifier(callee)
    ? names.has(callee.text)
    : ts.isPropertyAccessExpression(callee) && MAKERS.has(callee.name.text) && callee.expression.getText() !== 'document';
  return isMaker ? { given: node.arguments[1] } : null;
}

function judgeMaker(file, line, given) {
  if (!given || given.kind === ts.SyntaxKind.NullKeyword || (ts.isIdentifier(given) && given.text === 'undefined')) return;
  if (ts.isObjectLiteralExpression(given)) judgeProps(file, line, given);
  else add(file, line, 'hidden in props that cannot be read statically');
}

for (const file of files) {
  if (!IN_SCOPE.test(file)) continue;
  const source = parsed(ts, file, readFileSync(join(projectRoot, file), 'utf8'));
  const names = makerNames(source);
  const visit = (node) => {
    const line = () => lineAt(source, node);
    if (ts.isJsxAttribute(node) && node.name.getText(source) === 'style') judge(file, line(), node.initializer?.expression);
    if (ts.isJsxSpreadAttribute(node)) {
      if (ts.isObjectLiteralExpression(node.expression)) judgeProps(file, line(), node.expression);
      else add(file, line(), 'hidden in a spread that cannot be read statically');
    }
    const maker = propsOfMaker(node, names);
    if (maker) judgeMaker(file, line(), maker.given);
    ts.forEachChild(node, visit);
  };
  visit(source);
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-dd44', kind: 'deterministic', findings }));

function loadTypescript(root) {
  for (const base of [join(root, 'noop.js'), import.meta.url]) {
    try {
      return createRequire(base)('typescript');
    } catch {}
  }
  return null;
}

function parsed(ts, file, text) {
  const kind = file.endsWith('x') ? ts.ScriptKind.TSX : ts.ScriptKind.TS;
  const source = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true, kind);
  if ((source.parseDiagnostics ?? []).length > 0) {
    process.stderr.write(`cannot parse ${file}\n`);
    process.exit(2);
  }
  return source;
}
