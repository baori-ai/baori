// @paqad-rule-script
// rule_id: RL-80f5
// source: docs/instructions/rules/react/state.md
// kind: deterministic
// scope: changed-files
// runtime: node
// false_positive_surface: "Reads script files, HTML and SVG under packages/view/src and packages/view/public, except packages/view/public/fonts, with each script block and on* attribute of markup read as code. Reads calls by name through parentheses, casts, string keys, window, globalThis, self and parent frames, through .call, .apply and .bind, through Reflect.apply and Reflect.construct, and flags fetch and the others when destructured from a global. Any other reference to one of these names as a value, outside a call and outside a type, is a finding: a default parameter, an object value, a ternary branch, an argument (useSWR(url, fetch)), and a local that happens to share the name. Not seen: a global held in a variable first (const w = window; w.fetch()), a computed key, eval, and a load made by adding a script tag. Words in a string are not flagged."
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
const IN_SCOPE = /^packages\/view\/(?:src|public)\/.*\.(ts|tsx|js|jsx|mjs|mts|cts|cjs|html?|svg)$/;
const FONTS = /^packages\/view\/public\/fonts\//;
const MARKUP = /\.(?:html?|svg)$/;
const SCRIPT_BLOCK = /<script\b([^>]*)>([\s\S]*?)<\/script\s*>/gi;
const NOT_CODE = /\btype\s*=\s*["']?(?!module\b|text\/javascript\b|application\/javascript\b)[^"'\s>]/i;
const HANDLER = /\son[a-z]+\s*=\s*(?:"([^"]*)"|'([^']*)')/gi;
const DATA = /^packages\/view\/src\/data\//;
const GLOBALS = new Set(['window', 'globalThis', 'self', 'parent', 'top', 'opener', 'frames']);
const FORWARDERS = new Set(['call', 'apply', 'bind']);
const CALLS = new Set(['fetch', 'navigator.sendBeacon']);
const CONNECTIONS = new Set(['EventSource', 'WebSocket', 'XMLHttpRequest']);
const NETWORK = new Set([...CALLS, ...CONNECTIONS]);
const lineAt = (source, node) => source.getLineAndCharacterOfPosition(node.getStart(source)).line + 1;

function unwrapped(expression) {
  let node = expression;
  while (
    ts.isParenthesizedExpression(node) ||
    ts.isAsExpression(node) ||
    ts.isSatisfiesExpression(node) ||
    ts.isNonNullExpression(node) ||
    ts.isTypeAssertionExpression(node)
  ) {
    node = node.expression;
  }
  return node;
}

function pathOf(expression) {
  const node = unwrapped(expression);
  if (ts.isIdentifier(node)) return [node.text];
  if (ts.isPropertyAccessExpression(node)) {
    const receiver = pathOf(node.expression);
    return receiver && [...receiver, node.name.text];
  }
  if (ts.isElementAccessExpression(node) && ts.isStringLiteralLike(node.argumentExpression)) {
    const receiver = pathOf(node.expression);
    return receiver && [...receiver, node.argumentExpression.text];
  }
  return null;
}

function nameOf(expression) {
  const path = pathOf(expression);
  if (path === null) return null;
  const names = path.slice(path.findIndex((name) => !GLOBALS.has(name)));
  if (names.length === 1) return names[0];
  return names.length === 2 && names[0] === 'navigator' ? names.join('.') : null;
}

function calledName(expression) {
  const path = pathOf(expression);
  if (path === null) return null;
  const forwarded = path.length > 1 && FORWARDERS.has(path.at(-1));
  return forwarded ? nameOf(unwrapped(expression).expression) : nameOf(expression);
}

function viaReflect(node) {
  const path = pathOf(node.expression)?.join('.');
  if (path !== 'Reflect.apply' && path !== 'Reflect.construct') return null;
  const name = node.arguments[0] ? nameOf(node.arguments[0]) : null;
  return NETWORK.has(name) ? name : null;
}

function destructured(node) {
  if (!ts.isObjectBindingPattern(node.name) || !node.initializer) return null;
  const from = pathOf(node.initializer) ?? [];
  const onGlobal = from.length > 0 && from.every((name) => GLOBALS.has(name));
  const onNavigator = from.at(-1) === 'navigator';
  for (const element of node.name.elements) {
    const key = (element.propertyName ?? element.name).getText();
    if (onGlobal && NETWORK.has(key)) return key;
    if (onNavigator && key === 'sendBeacon') return 'navigator.sendBeacon';
  }
  return null;
}

const isReference = (node) => ts.isIdentifier(node) || ts.isPropertyAccessExpression(node) || ts.isElementAccessExpression(node);

function isOnlyAName(node) {
  const { parent } = node;
  if (ts.isShorthandPropertyAssignment(parent)) return false;
  return parent.name === node || parent.propertyName === node || parent.tagName === node || parent.label === node;
}

function isCalled(node) {
  let outer = node;
  while (unwrapped(outer.parent) === unwrapped(node)) outer = outer.parent;
  const { parent } = outer;
  if ((ts.isCallExpression(parent) || ts.isNewExpression(parent)) && parent.expression === outer) return true;
  if (!isReference(parent) || parent.expression !== outer || !FORWARDERS.has(pathOf(parent)?.at(-1))) return false;
  return ts.isCallExpression(parent.parent) && parent.parent.expression === parent;
}

function asValue(node) {
  if (!isReference(node) || (ts.isIdentifier(node) && isOnlyAName(node))) return null;
  const name = nameOf(node);
  return NETWORK.has(name) && !isCalled(node) ? name : null;
}

function reached(node) {
  if (ts.isVariableDeclaration(node)) return destructured(node);
  if (ts.isCallExpression(node)) {
    const name = calledName(node.expression);
    return viaReflect(node) ?? (CALLS.has(name) || (NETWORK.has(name) && FORWARDERS.has(pathOf(node.expression)?.at(-1))) ? name : null);
  }
  if (ts.isNewExpression(node) && CONNECTIONS.has(nameOf(node.expression))) return nameOf(node.expression);
  return asValue(node);
}

function codeIn(file, text) {
  if (!MARKUP.test(file)) return [{ code: text, firstLine: 1 }];
  const lineOf = (index) => text.slice(0, index).split('\n').length;
  const blocks = [...text.matchAll(SCRIPT_BLOCK)]
    .filter((m) => !NOT_CODE.test(m[1]))
    .map((m) => ({ code: m[2], firstLine: lineOf(m.index + m[0].indexOf('>') + 1) }));
  const handlers = [...text.matchAll(HANDLER)].map((m) => ({ code: m[1] ?? m[2], firstLine: lineOf(m.index + 1) }));
  return [...blocks, ...handlers];
}

function judge(file, { code, firstLine }) {
  const source = parsed(ts, file, code);
  const seen = new Set();
  const visit = (node) => {
    if (ts.isTypeNode(node) && !ts.isExpressionWithTypeArguments(node)) return;
    if (ts.isInterfaceDeclaration(node)) return;
    if (ts.isHeritageClause(node) && node.token === ts.SyntaxKind.ImplementsKeyword) return;
    const what = reached(node);
    const at = `${lineAt(source, node)}:${what}`;
    if (what && !seen.has(at)) {
      seen.add(at);
      findings.push({
        file,
        line: firstLine + lineAt(source, node) - 1,
        message: `${what} outside src/data/. Fix: move it to the module under packages/view/src/data/ and render its state.`,
        severity: 'high',
      });
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
}

for (const file of files) {
  if (!IN_SCOPE.test(file) || FONTS.test(file) || DATA.test(file)) continue;
  for (const piece of codeIn(file, readFileSync(join(projectRoot, file), 'utf8'))) judge(file, piece);
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-80f5', kind: 'deterministic', findings }));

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
