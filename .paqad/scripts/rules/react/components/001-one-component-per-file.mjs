// @paqad-rule-script
// rule_id: RL-7e6c
// source: docs/instructions/rules/react/components.md
// kind: deterministic
// scope: changed-files
// runtime: node
// false_positive_surface: "A component is a top-level PascalCase function holding JSX or createElement, a memo or forwardRef wrapper, a class that extends Component or PureComponent or holds JSX, or an anonymous default export of one of those. A component made by another factory is not seen, and a PascalCase helper that holds JSX counts as one. One class named after its file passes here: RL-a9a0, which bans classes, is read in review."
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
const IN_SCOPE = /^packages\/view\/src\/.*\.[jt]sx$/;
const SKIP = /\.(test|spec)\.[jt]sx$|(^|\/)__tests__\//;
const BASES = new Set(['Component', 'PureComponent']);
const WRAPPERS = new Set(['memo', 'forwardRef']);
const PASCAL = /^[A-Z]/;

function holdsJsx(node) {
  if (ts.isJsxElement(node) || ts.isJsxSelfClosingElement(node) || ts.isJsxFragment(node)) return true;
  if (ts.isCallExpression(node) && calleeName(node) === 'createElement') return true;
  return ts.forEachChild(node, holdsJsx) ?? false;
}

function calleeName(call) {
  const callee = ts.isPropertyAccessExpression(call.expression) ? call.expression.name : call.expression;
  return ts.isIdentifier(callee) ? callee.text : null;
}

function wrapperArgument(init) {
  if (!init || !ts.isCallExpression(init)) return null;
  return WRAPPERS.has(calleeName(init)) ? (init.arguments[0] ?? null) : null;
}

function isClassComponent(node) {
  const heritage = (node.heritageClauses ?? []).flatMap((clause) => clause.types);
  const named = (type) => {
    const name = ts.isPropertyAccessExpression(type.expression) ? type.expression.name : type.expression;
    return ts.isIdentifier(name) && BASES.has(name.text);
  };
  return heritage.some(named) || holdsJsx(node);
}

function isAnonymous(node) {
  const wrapped = wrapperArgument(node);
  if (wrapped) return !ts.isIdentifier(wrapped);
  return (ts.isArrowFunction(node) || ts.isFunctionExpression(node) || ts.isClassExpression(node)) && (ts.isClassExpression(node) ? isClassComponent(node) : holdsJsx(node));
}

function isDefaultExport(statement) {
  return (statement.modifiers ?? []).some((m) => m.kind === ts.SyntaxKind.DefaultKeyword);
}

function namedFunctions(source) {
  const found = [];
  for (const statement of source.statements) {
    if (ts.isFunctionDeclaration(statement) && statement.name) {
      found.push({ name: statement.name.text, node: statement, wrapped: null });
    }
    if (ts.isFunctionDeclaration(statement) && !statement.name && isDefaultExport(statement) && holdsJsx(statement)) {
      found.push({ name: null, node: statement, wrapped: null, known: true });
    }
    if (ts.isClassDeclaration(statement) && isClassComponent(statement) && (statement.name || isDefaultExport(statement))) {
      found.push({ name: statement.name?.text ?? null, node: statement, wrapped: null, known: true });
    }
    if (ts.isExportAssignment(statement) && !statement.isExportEquals && isAnonymous(statement.expression)) {
      found.push({ name: null, node: statement, wrapped: null, known: true });
    }
    if (!ts.isVariableStatement(statement)) continue;
    for (const d of statement.declarationList.declarations) {
      if (!ts.isIdentifier(d.name)) continue;
      const known = d.initializer && ts.isClassExpression(d.initializer) && isClassComponent(d.initializer);
      found.push({ name: d.name.text, node: d, wrapped: wrapperArgument(d.initializer), known });
    }
  }
  return found;
}

function componentsIn(source) {
  const named = namedFunctions(source);
  const candidates = named.filter((f) => f.known || (PASCAL.test(f.name) && (f.wrapped !== null || holdsJsx(f.node))));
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
  const ext = file.slice(-'.tsx'.length);
  const at = (c) => source.getLineAndCharacterOfPosition(c.node.getStart(source)).line + 1;
  for (const extra of components.slice(1)) {
    findings.push({
      file,
      line: at(extra),
      message: `Second component '${extra.name ?? 'the anonymous default export'}' in one file. Fix: move it to ${extra.name ?? 'its own named file'}${extra.name ? ext : ''}.`,
      severity: 'high',
    });
  }
  const only = components[0];
  if (components.length === 1 && only.name === null) {
    findings.push({
      file,
      line: at(only),
      message: `An anonymous default export is a component in ${stem}${ext}. Fix: name it ${stem}.`,
      severity: 'high',
    });
  }
  if (components.length === 1 && only.name !== null && only.name !== stem) {
    findings.push({
      file,
      line: at(only),
      message: `Component '${only.name}' is in ${stem}${ext}. Fix: name the file ${only.name}${ext}.`,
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
