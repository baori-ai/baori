// @paqad-rule-script
// rule_id: RL-7e6c
// source: docs/instructions/rules/react/components.md
// kind: deterministic
// scope: changed-files
// runtime: node
// false_positive_surface: "A component is a top-level PascalCase function holding JSX, or a memo or forwardRef wrapper. A component made by another factory is not seen, and a PascalCase helper that holds JSX counts as one."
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
const IN_SCOPE = /^packages\/view\/src\/.*\.tsx$/;
const SKIP = /\.(test|spec)\.tsx$|(^|\/)__tests__\//;
const WRAPPERS = new Set(['memo', 'forwardRef']);
const PASCAL = /^[A-Z]/;

function holdsJsx(node) {
  if (ts.isJsxElement(node) || ts.isJsxSelfClosingElement(node) || ts.isJsxFragment(node)) return true;
  return ts.forEachChild(node, holdsJsx) ?? false;
}

function wrapperArgument(init) {
  if (!init || !ts.isCallExpression(init)) return null;
  const callee = ts.isPropertyAccessExpression(init.expression) ? init.expression.name : init.expression;
  return ts.isIdentifier(callee) && WRAPPERS.has(callee.text) ? (init.arguments[0] ?? null) : null;
}

function namedFunctions(source) {
  const found = [];
  for (const statement of source.statements) {
    if (ts.isFunctionDeclaration(statement) && statement.name) {
      found.push({ name: statement.name.text, node: statement, wrapped: null });
    }
    if (!ts.isVariableStatement(statement)) continue;
    for (const d of statement.declarationList.declarations) {
      if (ts.isIdentifier(d.name)) found.push({ name: d.name.text, node: d, wrapped: wrapperArgument(d.initializer) });
    }
  }
  return found;
}

function componentsIn(source) {
  const named = namedFunctions(source);
  const candidates = named.filter((f) => PASCAL.test(f.name) && (f.wrapped !== null || holdsJsx(f.node)));
  const inner = new Set(
    candidates.flatMap((f) => (f.wrapped && ts.isIdentifier(f.wrapped) ? [f.wrapped.text] : [])),
  );
  return candidates.filter((f) => !inner.has(f.name));
}

for (const file of files) {
  if (!IN_SCOPE.test(file) || SKIP.test(file)) continue;
  const source = parsed(ts, file, readFileSync(join(projectRoot, file), 'utf8'));
  const components = componentsIn(source);
  const stem = file.slice(file.lastIndexOf('/') + 1, -'.tsx'.length);
  const at = (c) => source.getLineAndCharacterOfPosition(c.node.getStart(source)).line + 1;
  for (const extra of components.slice(1)) {
    findings.push({
      file,
      line: at(extra),
      message: `Second component '${extra.name}' in one file. Fix: move it to ${extra.name}.tsx.`,
      severity: 'high',
    });
  }
  const only = components[0];
  if (components.length === 1 && only.name !== stem) {
    findings.push({
      file,
      line: at(only),
      message: `Component '${only.name}' is in ${stem}.tsx. Fix: name the file ${only.name}.tsx.`,
      severity: 'high',
    });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-7e6c', kind: 'deterministic', findings }));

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
