// @paqad-rule-script
// rule_id: RL-7e6c
// source: docs/instructions/rules/react/components.md
// kind: deterministic
// scope: changed-files
// runtime: node
// false_positive_surface: "A component is a PascalCase function holding JSX or createElement (aliases followed, document.createElement not), a memo, forwardRef or lazy wrapper, a class that extends Component or PureComponent or holds JSX, or an anonymous default export of one of those. It counts when declared at the top level, inside another function, assigned as Card.Header, or held under a PascalCase key of a top-level object, in any script file under packages/view/src or packages/view/public, except packages/view/public/fonts. Not seen: a component made by another factory, by Object.assign or under a computed key. A PascalCase helper that holds JSX counts as one. One class named after its file passes here: RL-a9a0, which bans classes, is read in review."
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { extname, join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const ts = loadTypescript(projectRoot);
if (!ts) {
  process.stderr.write('typescript cannot be loaded\n');
  process.exit(2);
}
const IN_SCOPE = /^packages\/view\/(?:src|public)\/.*\.(ts|tsx|js|jsx|mjs|mts|cts|cjs)$/;
const FONTS = /^packages\/view\/public\/fonts\//;
const SKIP = /\.(test|spec)\.[cm]?[jt]sx?$|(^|\/)__tests__\//;
const BASES = new Set(['Component', 'PureComponent']);
const WRAPPERS = new Set(['memo', 'forwardRef', 'lazy']);
const MAKERS = new Set(['createElement']);
const PASCAL = /^[A-Z]/;
let makers = MAKERS;

function isReactMaker(node) {
  if (ts.isIdentifier(node)) return makers.has(node.text);
  return ts.isPropertyAccessExpression(node) && MAKERS.has(node.name.text) && node.expression.getText() !== 'document';
}

function aliasesIn(node, names) {
  if (ts.isImportSpecifier(node) && node.propertyName && MAKERS.has(node.propertyName.text)) names.add(node.name.text);
  if (ts.isVariableDeclaration(node) && node.initializer) {
    if (ts.isIdentifier(node.name) && isReactMaker(node.initializer)) names.add(node.name.text);
    if (ts.isObjectBindingPattern(node.name) && node.initializer.getText() !== 'document') {
      for (const el of node.name.elements) {
        if (el.propertyName && MAKERS.has(el.propertyName.getText())) names.add(el.name.getText());
      }
    }
  }
  ts.forEachChild(node, (child) => void aliasesIn(child, names));
  return names;
}

function holdsJsx(node) {
  if (ts.isJsxElement(node) || ts.isJsxSelfClosingElement(node) || ts.isJsxFragment(node)) return true;
  if (ts.isCallExpression(node) && isReactMaker(node.expression)) return true;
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

const isFunctionValue = (node) => ts.isArrowFunction(node) || ts.isFunctionExpression(node);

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
  return (isFunctionValue(node) && holdsJsx(node)) || (ts.isClassExpression(node) && isClassComponent(node));
}

function isDefaultExport(statement) {
  return (statement.modifiers ?? []).some((m) => m.kind === ts.SyntaxKind.DefaultKeyword);
}

function makesComponent(value) {
  return Boolean(value) && (wrapperArgument(value) !== null || (isFunctionValue(value) && holdsJsx(value)));
}

function objectMembers(owner, value) {
  return value.properties.filter((p) => ts.isPropertyAssignment(p) && p.name && PASCAL.test(p.name.getText()) && makesComponent(p.initializer)).map((p) => ({ name: `${owner}.${p.name.getText()}`, node: p, wrapped: null, known: true }));
}

function declared(d) {
  if (!ts.isIdentifier(d.name)) return [];
  if (d.initializer && ts.isObjectLiteralExpression(d.initializer)) return objectMembers(d.name.text, d.initializer);
  const known = d.initializer && ts.isClassExpression(d.initializer) && isClassComponent(d.initializer);
  return [{ name: d.name.text, node: d, wrapped: wrapperArgument(d.initializer), known }];
}

function assignedStatic(statement) {
  const assigned = ts.isExpressionStatement(statement) ? statement.expression : null;
  if (!assigned || !ts.isBinaryExpression(assigned) || assigned.operatorToken.kind !== ts.SyntaxKind.EqualsToken) return [];
  if (!ts.isPropertyAccessExpression(assigned.left) || !makesComponent(assigned.right)) return [];
  return PASCAL.test(assigned.left.name.text) ? [{ name: assigned.left.getText(), node: statement, wrapped: null, known: true }] : [];
}

function namedFunctions(source) {
  const found = [];
  for (const statement of source.statements) {
    found.push(...assignedStatic(statement));
    if (ts.isFunctionDeclaration(statement) && statement.name) found.push({ name: statement.name.text, node: statement, wrapped: null });
    if (ts.isFunctionDeclaration(statement) && !statement.name && isDefaultExport(statement) && holdsJsx(statement)) found.push({ name: null, node: statement, wrapped: null, known: true });
    if (ts.isClassDeclaration(statement) && isClassComponent(statement) && (statement.name || isDefaultExport(statement))) found.push({ name: statement.name?.text ?? null, node: statement, wrapped: null, known: true });
    if (ts.isExportAssignment(statement) && !statement.isExportEquals && isAnonymous(statement.expression)) found.push({ name: null, node: statement, wrapped: null, known: true });
    if (ts.isVariableStatement(statement)) found.push(...statement.declarationList.declarations.flatMap(declared));
  }
  return found;
}

function nestedIn(source) {
  const found = [];
  const visit = (node, depth) => {
    const named = (ts.isFunctionDeclaration(node) && node.name && holdsJsx(node)) || (ts.isVariableDeclaration(node) && ts.isIdentifier(node.name) && makesComponent(node.initializer));
    if (depth > 0 && named && PASCAL.test(node.name.text)) found.push({ name: node.name.text, node, wrapped: null, known: true });
    const inside = depth > 0 || ts.isFunctionLike(node);
    ts.forEachChild(node, (child) => visit(child, inside ? 1 : 0));
  };
  visit(source, 0);
  return found;
}

function componentsIn(source) {
  const named = namedFunctions(source);
  const candidates = named.filter((f) => f.known || (PASCAL.test(f.name) && (f.wrapped !== null || holdsJsx(f.node))));
  const inner = new Set(candidates.flatMap((f) => (f.wrapped && ts.isIdentifier(f.wrapped) ? [f.wrapped.text] : [])));
  return [...candidates.filter((f) => !inner.has(f.name)), ...nestedIn(source)];
}

for (const file of files) {
  if (!IN_SCOPE.test(file) || FONTS.test(file) || SKIP.test(file)) continue;
  const source = parsed(ts, file, readFileSync(join(projectRoot, file), 'utf8'));
  makers = aliasesIn(source, new Set(MAKERS));
  const components = componentsIn(source);
  const ext = extname(file);
  const stem = file.slice(file.lastIndexOf('/') + 1, -ext.length);
  const at = (c) => source.getLineAndCharacterOfPosition(c.node.getStart(source)).line + 1;
  const add = (c, message) => findings.push({ file, line: at(c), message, severity: 'high' });
  for (const extra of components.slice(1)) {
    const own = extra.name?.split('.').at(-1);
    add(extra, `Second component '${extra.name ?? 'the anonymous default export'}' in one file. Fix: move it to ${own ?? 'its own named file'}${own ? ext : ''}.`);
  }
  const only = components[0];
  if (components.length === 1 && only.name === null) add(only, `An anonymous default export is a component in ${stem}${ext}. Fix: name it ${stem}.`);
  if (components.length === 1 && only.name !== null && only.name !== stem) add(only, `Component '${only.name}' is in ${stem}${ext}. Fix: name the file ${only.name.split('.').at(-1)}${ext}.`);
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
