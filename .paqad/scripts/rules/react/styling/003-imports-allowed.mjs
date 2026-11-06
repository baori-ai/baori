// @paqad-rule-script
// rule_id: RL-2d58
// source: docs/instructions/rules/react/styling.md
// kind: deterministic
// scope: changed-files
// runtime: node
// false_positive_surface: "Reads import, export from, import(), require() and CSS @import, @use and @forward in the view source under packages/view/src and packages/view/public, except packages/view/public/fonts; refuses a protocol-relative path, a node_modules path and a relative path that leaves packages/view; and flags an off-origin url() in any style file or string, and an off-origin load attribute on a loading tag in JSX, createElement or jsx under any import, const or destructured alias, in HTML or SVG, or in a plain string of a script. An anchor's href is a link, not a load, and passes. Not seen: a computed module name or url, a url set from code (link.href = x), a url in a template with a substitution, and a copy of the code pasted into the view."
import { readFileSync } from 'node:fs';
import { createRequire } from 'node:module';
import { join, posix } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const ts = loadTypescript(projectRoot);
if (!ts) {
  process.stderr.write('typescript cannot be loaded\n');
  process.exit(2);
}
const IN_SCOPE = /^packages\/view\/(?:src|public)\//;
const FONTS = /^packages\/view\/public\/fonts\//;
const SCRIPT = /\.(?:ts|tsx|js|jsx|mjs|mts|cts|cjs)$/;
const STYLE = /\.(?:css|scss|sass|less|styl)$/;
const MARKUP = /\.(?:html?|svg)$/;
const ALLOWED = ['react', 'react-dom', '@dagrejs/dagre'];
const INTERNAL = /^(?:node:|sass:|@baori\/)/;
const OFF_ORIGIN = /^(?:[a-z][a-z0-9+.-]*:)?\/\//i;
const NODE_MODULES = /(?:^|\/)node_modules(?:\/|$)/;
const CSS_IMPORT = /@(?:import|use|forward)(?:\s+|(?=['"(]))(?:\([^)]*\)\s*)?(?:url\(\s*)?['"]?([^'")\s;]+)/gi;
const CSS_URL = /(?<!@import\s+)url\(\s*['"]?([^'")\s]+)/gi;
const LOADERS = new Set(['link', 'script', 'img', 'source', 'iframe', 'embed', 'object', 'video', 'audio', 'track', 'image']);
const LOAD_ATTRS = new Set(['src', 'href', 'srcSet', 'srcset', 'data', 'poster', 'xlinkHref']);
const MAKERS = new Set(['createElement', 'jsx', 'jsxs']);
const MARKUP_LOAD = new RegExp(`<(?:${[...LOADERS].join('|')})\\b[^>]*?\\s(?:src|href|srcset|data|poster|xlink:href)\\s*=\\s*["']?((?:[a-z][a-z0-9+.-]*:)?//[^"'\\s>]+)`, 'gi');
const lineOf = (text, index) => text.slice(0, index).split('\n').length;

function allowed(file, name) {
  if (OFF_ORIGIN.test(name) || NODE_MODULES.test(name)) return false;
  if (name.startsWith('.')) return `${posix.normalize(posix.join(posix.dirname(file), name))}/`.startsWith('packages/view/');
  return name.startsWith('/') || INTERNAL.test(name) || ALLOWED.some((one) => name === one || name.startsWith(`${one}/`));
}

function add(file, line, name) {
  findings.push({
    file,
    line,
    message: `The view imports '${name}', outside ${ALLOWED.join(', ')}, @baori/* and its own files. No CSS framework, UI kit or icon pack. Fix: remove it; adding a package needs a ruling from the owner.`,
    severity: 'high',
  });
}

function addOffOrigin(file, line, url) {
  findings.push({
    file,
    line,
    message: `The view loads '${url}' from off its own origin. No CDN anywhere. Fix: serve a copy from the view's own origin by a local path; packages/view/public/ is judged by this rule too, and anything new needs a ruling from the owner.`,
    severity: 'high',
  });
}

function moduleNamed(node) {
  if (ts.isImportDeclaration(node) || ts.isExportDeclaration(node)) return node.moduleSpecifier;
  if (ts.isImportEqualsDeclaration(node) && ts.isExternalModuleReference(node.moduleReference)) return node.moduleReference.expression;
  if (!ts.isCallExpression(node) || node.arguments.length !== 1) return undefined;
  const call = node.expression.kind === ts.SyntaxKind.ImportKeyword || (ts.isIdentifier(node.expression) && node.expression.text === 'require');
  return call ? node.arguments[0] : undefined;
}

function checkLoad(file, line, tag, pairs) {
  if (!LOADERS.has(tag)) return;
  for (const [name, value] of pairs) {
    if (LOAD_ATTRS.has(name) && value && ts.isStringLiteralLike(value) && OFF_ORIGIN.test(value.text)) addOffOrigin(file, line, value.text);
  }
}

function jsxPairs(node) {
  return node.attributes.properties.filter(ts.isJsxAttribute).map((attr) => {
    const given = attr.initializer;
    return [attr.name.getText(), given && ts.isJsxExpression(given) ? given.expression : given];
  });
}

function isReactMaker(node) {
  if (ts.isIdentifier(node)) return MAKERS.has(node.text);
  return ts.isPropertyAccessExpression(node) && MAKERS.has(node.name.text);
}

function aliasesIn(node, names) {
  if (ts.isImportSpecifier(node) && node.propertyName && MAKERS.has(node.propertyName.text)) names.add(node.name.text);
  if (ts.isVariableDeclaration(node) && node.initializer) {
    if (ts.isIdentifier(node.name) && isReactMaker(node.initializer)) names.add(node.name.text);
    if (ts.isObjectBindingPattern(node.name)) {
      for (const el of node.name.elements) {
        if (el.propertyName && MAKERS.has(el.propertyName.getText())) names.add(el.name.getText());
      }
    }
  }
  ts.forEachChild(node, (child) => void aliasesIn(child, names));
  return names;
}

function makerPairs(node, makers) {
  const callee = ts.isPropertyAccessExpression(node.expression) ? node.expression.name : node.expression;
  const [tag, props] = node.arguments;
  if (!ts.isIdentifier(callee) || !makers.has(callee.text) || !tag || !ts.isStringLiteralLike(tag)) return null;
  if (!props || !ts.isObjectLiteralExpression(props)) return null;
  return { tag: tag.text, pairs: props.properties.filter(ts.isPropertyAssignment).map((p) => [p.name.getText(), p.initializer]) };
}

function checkScript(file, text) {
  const source = parsed(ts, file, text);
  const makers = aliasesIn(source, new Set(MAKERS));
  const visit = (node) => {
    const line = () => source.getLineAndCharacterOfPosition(node.getStart(source)).line + 1;
    const named = moduleNamed(node);
    if (named && ts.isStringLiteralLike(named) && !allowed(file, named.text)) add(file, line(), named.text);
    if (ts.isStringLiteralLike(node)) {
      checkCss(file, node.text, line());
      checkMarkup(file, node.text, line());
    }
    if (ts.isJsxSelfClosingElement(node) || ts.isJsxOpeningElement(node)) checkLoad(file, line(), node.tagName.getText(), jsxPairs(node));
    const made = ts.isCallExpression(node) ? makerPairs(node, makers) : null;
    if (made) checkLoad(file, line(), made.tag, made.pairs);
    ts.forEachChild(node, visit);
  };
  visit(source);
}

function checkCss(file, text, atLine) {
  const line = (index) => atLine ?? lineOf(text, index);
  for (const m of text.matchAll(CSS_IMPORT)) {
    if (!allowed(file, m[1])) add(file, line(m.index), m[1]);
  }
  for (const m of text.matchAll(CSS_URL)) {
    if (OFF_ORIGIN.test(m[1])) addOffOrigin(file, line(m.index), m[1]);
  }
}

function checkMarkup(file, text, atLine) {
  for (const m of text.matchAll(MARKUP_LOAD)) addOffOrigin(file, atLine ?? lineOf(text, m.index), m[1]);
}

for (const file of files) {
  if (!IN_SCOPE.test(file) || FONTS.test(file)) continue;
  const known = SCRIPT.test(file) || STYLE.test(file) || MARKUP.test(file);
  if (!known) continue;
  const text = readFileSync(join(projectRoot, file), 'utf8');
  if (SCRIPT.test(file)) checkScript(file, text);
  else checkCss(file, text);
  if (MARKUP.test(file)) checkMarkup(file, text);
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-2d58', kind: 'deterministic', findings }));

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
