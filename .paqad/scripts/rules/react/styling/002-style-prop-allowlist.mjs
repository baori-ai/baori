// @paqad-rule-script
// rule_id: RL-dd44
// source: docs/instructions/rules/react/styling.md
// kind: deterministic
// scope: changed-files
// runtime: node
// false_positive_surface: "Reads script files under packages/view/src and packages/view/public, except packages/view/public/fonts; HTML is not read here, so a style block in HTML is judged as CSS by the color, motion and imports scripts. Reads style props in JSX, createElement, cloneElement and the jsx runtime's jsx and jsxs, by import alias, by const alias and through destructuring, and flags any spread of props it cannot read, on a component too. A style tag is refused, and so is one written in the text of dangerouslySetInnerHTML. transform must be computed: a string or number, a template with no substitution, or a ternary, concatenation or cast of only those is a finding. Not seen: an element's style set from code, element.style.color = x; raw HTML held in a variable; a maker passed as an argument or held in a property; and whether a computed transform is truly dynamic. document.createElement is not React's and is left alone."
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
const IN_SCOPE = /^packages\/view\/(?:src|public)\/.*\.(tsx|jsx|ts|js|mjs|mts|cts|cjs)$/;
const FONTS = /^packages\/view\/public\/fonts\//;
const MAKERS = new Set(['createElement', 'cloneElement', 'jsx', 'jsxs']);
const RAW_HTML = 'dangerouslySetInnerHTML';
const STYLE_TAG = /<style[\s>]/i;
const lineAt = (source, node) => source.getLineAndCharacterOfPosition(node.getStart(source)).line + 1;
const add = (file, line, what) =>
  findings.push({
    file,
    line,
    message: `Style prop ${what}. Fix: a style prop holds a computed transform and nothing else; everything else comes from tokens.css through a class.`,
    severity: 'high',
  });
const addTag = (file, line) =>
  findings.push({
    file,
    line,
    message: 'A style tag in view code. Fix: put the rule in a CSS file, with its values from tokens.css.',
    severity: 'high',
  });

function isLiteralValue(node) {
  if (ts.isStringLiteralLike(node) || ts.isNumericLiteral(node)) return true;
  if (ts.isParenthesizedExpression(node) || ts.isAsExpression(node) || ts.isSatisfiesExpression(node) || ts.isNonNullExpression(node)) return isLiteralValue(node.expression);
  if (ts.isBinaryExpression(node)) return isLiteralValue(node.left) && isLiteralValue(node.right);
  if (ts.isConditionalExpression(node)) return isLiteralValue(node.whenTrue) && isLiteralValue(node.whenFalse);
  return false;
}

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
    else if (ts.isPropertyAssignment(property) && isLiteralValue(property.initializer)) add(file, line, 'holding a literal transform');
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

function isReactMaker(node) {
  if (ts.isIdentifier(node)) return MAKERS.has(node.text);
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

function propsOfMaker(node, names) {
  if (!ts.isCallExpression(node)) return null;
  const callee = node.expression;
  const isMaker = ts.isIdentifier(callee) ? names.has(callee.text) : isReactMaker(callee);
  return isMaker ? { tag: node.arguments[0], given: node.arguments[1] } : null;
}

function judgeMaker(file, line, { tag, given }) {
  if (tag && ts.isStringLiteralLike(tag) && tag.text === 'style') addTag(file, line);
  if (!given || given.kind === ts.SyntaxKind.NullKeyword || (ts.isIdentifier(given) && given.text === 'undefined')) return;
  if (ts.isObjectLiteralExpression(given)) judgeProps(file, line, given);
  else add(file, line, 'hidden in props that cannot be read statically');
}

function holdsRawStyleTag(node) {
  const isRaw = (ts.isJsxAttribute(node) || ts.isPropertyAssignment(node)) && node.name.getText() === RAW_HTML;
  return isRaw && STYLE_TAG.test(node.initializer?.getText() ?? '');
}

for (const file of files) {
  if (!IN_SCOPE.test(file) || FONTS.test(file)) continue;
  const source = parsed(ts, file, readFileSync(join(projectRoot, file), 'utf8'));
  const names = aliasesIn(source, new Set(MAKERS));
  const visit = (node) => {
    const line = () => lineAt(source, node);
    if ((ts.isJsxOpeningElement(node) || ts.isJsxSelfClosingElement(node)) && node.tagName.getText(source) === 'style') addTag(file, line());
    if (holdsRawStyleTag(node)) addTag(file, line());
    if (ts.isJsxAttribute(node) && node.name.getText(source) === 'style') judge(file, line(), node.initializer?.expression);
    if (ts.isJsxSpreadAttribute(node)) {
      if (ts.isObjectLiteralExpression(node.expression)) judgeProps(file, line(), node.expression);
      else add(file, line(), 'hidden in a spread that cannot be read statically');
    }
    const maker = propsOfMaker(node, names);
    if (maker) judgeMaker(file, line(), maker);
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
