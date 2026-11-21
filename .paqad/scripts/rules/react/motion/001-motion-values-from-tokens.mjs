// @paqad-rule-script
// rule_id: RL-f2d7
// source: docs/instructions/rules/react/motion.md
// kind: deterministic
// scope: changed-files
// runtime: node
// false_positive_surface: "Reads CSS declarations in any case, object keys, style assignment and setProperty by name in the script, style, HTML and SVG files under packages/view/src and packages/view/public, except packages/view/public/fonts, and checks each var() name against the --duration-* and --ease-* names in tokens.css, with a duration or delay needing a duration token and a timing function an easing token. An object key's whole value is read through the TypeScript parser, across lines: arithmetic over a token, a template with a substitution, a negative time, and a string or number anywhere in a ternary's branches, a call's arguments or a concatenation are findings, and any string there that is not a token is flagged. A ternary's condition is not read. Not seen: timing passed to element.animate(), a value held in a variable as an object key's value, and a script block in HTML. style.cssText and CSS inside a string or template are not parsed: a number straight after the property name on its line is flagged, and anything else there passes."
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
const FONTS = /^packages\/view\/public\/fonts\//;
const IN_SCOPE = /^packages\/view\/(?:src|public)\/.*\.(ts|tsx|js|jsx|mjs|mts|cts|cjs|css|scss|sass|less|styl|html?|svg)$/;
const STYLE_OR_MARKUP = /\.(css|scss|sass|less|styl|html?|svg)$/;
const TOKENS = 'packages/view/src/tokens.css';
const TOKENS_IMPORT = /@import\s+['"]@baori\/tokens\/([\w./-]+\.css)['"]/g;
const KEBAB = '(?:-(?:webkit|moz|ms|o)-)?(?:transition|animation)(?:-duration|-delay|-timing-function)?';
const CAMEL = '(?:[wW]ebkit|Moz|ms|O)?(?:[tT]ransition|[aA]nimation)(?:Duration|Delay|TimingFunction)?';
const QUOTE = '[\'"`]';
const CSS_VALUE = new RegExp(`(?:^|[;{\\s"'])(${KEBAB})\\s*:\\s*([^;}"']+)`, 'gi');
const CSS_LOCAL = /(?:^|[;{\s])(--[\w-]+)\s*:\s*([^;}]+)/g;
const JS_VALUE = new RegExp(`(?:\\b(${CAMEL})|(${QUOTE})(${CAMEL}|${KEBAB})\\2)\\s*:\\s*(?:(${QUOTE})([\\s\\S]*?)\\4|(\\d[\\d.]*)(?![\\w.])|([^,;}\\n]+))`, 'g');
const MOTION_KEY = new RegExp(`^(?:${CAMEL}|${KEBAB})$`);
const JS_LOCAL = new RegExp(`(${QUOTE})(--[\\w-]+)\\1\\s*:\\s*(${QUOTE})(.*?)\\3`, 'g');
const JS_ASSIGN = new RegExp(`\\.style\\s*(?:\\??\\.\\s*(${CAMEL})|(?:\\?\\.\\s*)?\\[\\s*(${QUOTE})(${CAMEL}|${KEBAB})\\2\\s*\\])\\s*=(?!=)\\s*([^;\\n]+)`, 'g');
const JS_SET = new RegExp(`\\.setProperty\\(\\s*(${QUOTE})(${KEBAB}|--[\\w-]+)\\1\\s*,\\s*(${QUOTE})(.*?)\\3`, 'g');
const LITERAL = /(?<![\w-])(?:-?\d*\.?\d+m?s\b|ease(?:-in|-out|-in-out)?\b|linear\b|step-start\b|step-end\b|cubic-bezier\(|steps\()/i;
const LOCAL_LITERAL = /(?<![\w-])(?:-?\d*\.?\d+m?s\b|cubic-bezier\(|steps\()/i;
const ARITHMETIC = /\b(?:calc|min|max|clamp)\(|[*/]/i;
const MOTION_TOKEN = /(--(?:duration|ease)-[a-z0-9-]+)\s*:\s*([^;}]+)/g;
const DURATION = /^\d*\.?\d+m?s$/;
const EASING = /^(?:linear|ease(?:-in|-out|-in-out)?|step-start|step-end|cubic-bezier\(.*\)|steps\(.*\))$/;
const FIX = 'Fix: use var(--duration-*) and var(--ease-*) from @baori/tokens (packages/tokens/src/tokens.css).';

const lineAt = (text, index) => text.slice(0, index).split('\n').length;

function motionTokens() {
  let text;
  try {
    text = readFileSync(join(projectRoot, TOKENS), 'utf8');
    for (const m of text.matchAll(TOKENS_IMPORT)) text += readFileSync(join(projectRoot, 'packages/tokens/src', m[1]), 'utf8');
  } catch (error) {
    process.stderr.write(`cannot read ${TOKENS}: ${error.message}\n`);
    process.exit(2);
  }
  const found = new Map([...text.matchAll(MOTION_TOKEN)].map((m) => [m[1], m[2].trim()]));
  if (found.size === 0) {
    process.stderr.write(`${TOKENS} holds no --duration-* or --ease-* token\n`);
    process.exit(2);
  }
  return found;
}

function varsIn(value) {
  const parts = [];
  let rest = '';
  let at = 0;
  for (;;) {
    const start = value.toLowerCase().indexOf('var(', at);
    if (start < 0) return { parts, rest: rest + value.slice(at) };
    rest += value.slice(at, start);
    let depth = 1;
    let end = start + 4;
    for (; end < value.length && depth > 0; end++) {
      if (value[end] === '(') depth++;
      if (value[end] === ')') depth--;
    }
    parts.push(value.slice(start + 4, end - 1));
    at = end;
  }
}

function wrongReference(part, tokens) {
  const comma = part.indexOf(',');
  const name = (comma < 0 ? part : part.slice(0, comma)).trim();
  if (!tokens.has(name)) return `var(${name}) is not a --duration-* or --ease-* token in tokens.css`;
  if (comma < 0) return null;
  const fallback = varsIn(part.slice(comma + 1));
  if (fallback.rest.trim() !== '') return `var(${name}) has the literal fallback '${fallback.rest.trim()}'`;
  return fallback.parts.map((inner) => wrongReference(inner, tokens)).find(Boolean) ?? null;
}

function wrongKind(property, parts) {
  const want = /duration|delay/i.test(property) ? '--duration-' : /timing/i.test(property) ? '--ease-' : null;
  if (want === null) return null;
  const other = parts.map((part) => part.split(',')[0].trim()).find((name) => !name.startsWith(want));
  return other ? `${property} takes a ${want}* token, not var(${other})` : null;
}

function offence(rawValue, tokens, property) {
  const trimmed = rawValue.trim();
  if (trimmed.toLowerCase() === 'none') return null;
  if (trimmed.includes('${')) return `the template '${trimmed}' cannot be read as a token`;
  const { parts, rest } = varsIn(trimmed);
  const wrong = parts.map((part) => wrongReference(part, tokens)).find(Boolean) ?? wrongKind(property, parts);
  if (wrong) return wrong;
  if (ARITHMETIC.test(rest)) return `'${trimmed}' does arithmetic over a token`;
  if (LITERAL.test(rest) || parts.length === 0) return `the value '${trimmed}' is not a token`;
  return null;
}

function localOffence(name, value, tokens) {
  if (tokens.has(name)) return `${name} redefines a motion token outside tokens.css`;
  if (LOCAL_LITERAL.test(value)) return `the local ${name} holds the literal timing '${value.trim()}'`;
  return null;
}

function judge(file, text, index, what, why) {
  if (why) findings.push({ file, line: lineAt(text, index), message: `${what}: ${why}. ${FIX}`, severity: 'high' });
}

function checkTokensFile(file, text) {
  for (const m of text.matchAll(MOTION_TOKEN)) {
    const value = m[2].trim();
    const right = m[1].startsWith('--duration-') ? DURATION : EASING;
    if (!right.test(value)) {
      findings.push({ file, line: lineAt(text, m.index), message: `${m[1]} holds '${value}', which is not a ${m[1].startsWith('--duration-') ? 'time' : 'timing function'}. Fix: give the token a real value.`, severity: 'high' });
    }
  }
}

function checkCss(file, text, tokens) {
  for (const m of text.matchAll(CSS_VALUE)) judge(file, text, m.index + m[0].indexOf(m[1]), m[1], offence(m[2], tokens, m[1]));
  for (const m of text.matchAll(CSS_LOCAL)) judge(file, text, m.index + m[0].indexOf(m[1]), m[1], localOffence(m[1], m[2], tokens));
}

function assignedOffence(rawValue, tokens, property) {
  const value = rawValue.trim();
  const quoted = /^(['"`])(.*)\1$/.exec(value);
  if (quoted) return offence(quoted[2], tokens, property);
  return `'${value}' cannot be read as a token`;
}

function keyOf(name) {
  if (ts.isComputedPropertyName(name)) return ts.isStringLiteralLike(name.expression) ? name.expression.text : null;
  return ts.isIdentifier(name) || ts.isStringLiteralLike(name) ? name.text : null;
}

function valueOffence(node, tokens, property) {
  if (ts.isTypeNode(node)) return null;
  if (ts.isStringLiteralLike(node)) return node.text.trim() === '' ? null : offence(node.text, tokens, property);
  if (ts.isTemplateExpression(node)) return `the template '${node.getText()}' cannot be read as a token`;
  if (ts.isNumericLiteral(node)) return `the value '${node.text}' holds a number, not a token`;
  const inner = (child) => valueOffence(child, tokens, property);
  if (ts.isConditionalExpression(node)) return inner(node.whenTrue) ?? inner(node.whenFalse);
  if (ts.isElementAccessExpression(node)) return inner(node.expression);
  if (ts.isPropertyAssignment(node)) return inner(node.initializer);
  return ts.forEachChild(node, inner) ?? null;
}

/** Judges each motion key's whole value and returns where each key stands, for the text pass to leave alone. */
function checkValues(file, text, tokens) {
  const kind = file.endsWith('x') ? ts.ScriptKind.TSX : ts.ScriptKind.TS;
  const source = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true, kind);
  const judged = new Set();
  const visit = (node) => {
    const key = ts.isPropertyAssignment(node) ? keyOf(node.name) : null;
    if (key !== null && MOTION_KEY.test(key)) {
      judged.add(node.name.getStart(source));
      judge(file, text, node.name.getStart(source), key, valueOffence(node.initializer, tokens, key));
      return;
    }
    const [name, value] = ts.isCallExpression(node) && ts.isPropertyAccessExpression(node.expression) && node.expression.name.text === 'setProperty' ? node.arguments : [];
    if (name && value && ts.isStringLiteralLike(name) && MOTION_KEY.test(name.text) && !ts.isStringLiteralLike(value)) {
      judge(file, text, node.getStart(source), name.text, valueOffence(value, tokens, name.text));
    }
    ts.forEachChild(node, visit);
  };
  visit(source);
  return judged;
}

function expressionOffence(raw, tokens, property) {
  const strings = [...raw.matchAll(/(['"`])(.*?)\1/g)];
  const wrong = strings.map((one) => offence(one[2], tokens, property)).find(Boolean);
  if (wrong) return wrong;
  const rest = strings.reduce((text, one) => text.replace(one[0], ''), raw);
  return /(?<![\w.$[])\d/.test(rest) ? `the value '${raw.trim()}' holds a number, not a token` : null;
}

function checkScript(file, text, tokens) {
  const judged = checkValues(file, text, tokens);
  for (const m of text.matchAll(JS_VALUE)) {
    if (judged.has(m.index)) continue;
    const property = m[1] ?? m[3];
    const number = m[6] === undefined ? null : `the value '${m[6]}' is not a token`;
    const why = number ?? (m[7] === undefined ? offence(m[5], tokens, property) : expressionOffence(m[7], tokens, property));
    judge(file, text, m.index, property, why);
  }
  for (const m of text.matchAll(JS_LOCAL)) judge(file, text, m.index, m[2], localOffence(m[2], m[4], tokens));
  for (const m of text.matchAll(JS_ASSIGN)) judge(file, text, m.index, m[1] ?? m[3], assignedOffence(m[4], tokens, m[1] ?? m[3]));
  for (const m of text.matchAll(JS_SET)) {
    const why = m[2].startsWith('--') ? localOffence(m[2], m[4], tokens) : offence(m[4], tokens, m[2]);
    judge(file, text, m.index, m[2], why);
  }
}

const inScope = files.filter((file) => IN_SCOPE.test(file) && !FONTS.test(file));
const tokens = inScope.length > 0 ? motionTokens() : new Map();
for (const file of inScope) {
  const text = readFileSync(join(projectRoot, file), 'utf8');
  if (file === TOKENS) checkTokensFile(file, text);
  else if (STYLE_OR_MARKUP.test(file)) checkCss(file, text, tokens);
  else checkScript(file, text, tokens);
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-f2d7', kind: 'deterministic', findings }));

function loadTypescript(root) {
  for (const base of [join(root, 'noop.js'), import.meta.url]) {
    try {
      return createRequire(base)('typescript');
    } catch {}
  }
  return null;
}
