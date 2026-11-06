// @paqad-rule-script
// rule_id: RL-dd44
// source: docs/instructions/rules/react/styling.md
// kind: deterministic
// scope: changed-files
// runtime: node
// false_positive_surface: "Reads JSX style props only. A style passed through a spread of props or createElement is not seen."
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
const IN_SCOPE = /^packages\/view\/src\/.*\.(tsx|jsx)$/;
const lineAt = (source, node) => source.getLineAndCharacterOfPosition(node.getStart(source)).line + 1;
const add = (file, line, what) =>
  findings.push({
    file,
    line,
    message: `Style prop ${what}. Fix: a style prop holds transform and nothing else; everything else comes from tokens.css through a class.`,
    severity: 'high',
  });

function judge(file, source, attribute) {
  const line = lineAt(source, attribute);
  const value = attribute.initializer?.expression;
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

for (const file of files) {
  if (!IN_SCOPE.test(file)) continue;
  const source = parsed(ts, file, readFileSync(join(projectRoot, file), 'utf8'));
  const visit = (node) => {
    if (ts.isJsxAttribute(node) && node.name.getText(source) === 'style') judge(file, source, node);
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
