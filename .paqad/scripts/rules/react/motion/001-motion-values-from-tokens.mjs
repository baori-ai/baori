// @paqad-rule-script
// rule_id: RL-f2d7
// source: docs/instructions/rules/react/motion.md
// kind: deterministic
// scope: changed-files
// runtime: node
// false_positive_surface: "Reads CSS declarations, object keys, style assignment and setProperty by name in the view source, and checks each var() name against the --duration-* and --ease-* names in tokens.css. Not seen: timing passed to element.animate(), a value held in a variable as an object key's value, style.cssText, and CSS inside a template string."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const IN_SCOPE = /^packages\/view\/src\/.*\.(ts|tsx|js|jsx|mjs|css)$/;
const TOKENS = 'packages/view/src/tokens.css';
const KEBAB = '(?:-(?:webkit|moz|ms|o)-)?(?:transition|animation)(?:-duration|-delay|-timing-function)?';
const CAMEL = '(?:[wW]ebkit|Moz|ms|O)?(?:[tT]ransition|[aA]nimation)(?:Duration|Delay|TimingFunction)?';
const QUOTE = '[\'"`]';
const CSS_VALUE = new RegExp(`(?:^|[;{\\s])(${KEBAB})\\s*:\\s*([^;}]+)`, 'g');
const CSS_LOCAL = /(?:^|[;{\s])(--[\w-]+)\s*:\s*([^;}]+)/g;
const JS_VALUE = new RegExp(`(?:\\b(${CAMEL})|(${QUOTE})(${CAMEL}|${KEBAB})\\2)\\s*:\\s*(?:(${QUOTE})(.*?)\\4|(\\d[\\d.]*)(?![\\w.]))`, 'g');
const JS_LOCAL = new RegExp(`(${QUOTE})(--[\\w-]+)\\1\\s*:\\s*(${QUOTE})(.*?)\\3`, 'g');
const JS_ASSIGN = new RegExp(`\\.style\\s*(?:\\??\\.\\s*(${CAMEL})|\\[\\s*(${QUOTE})(${CAMEL}|${KEBAB})\\2\\s*\\])\\s*=(?!=)\\s*([^;\\n]+)`, 'g');
const JS_SET = new RegExp(`\\.setProperty\\(\\s*(${QUOTE})(${KEBAB}|--[\\w-]+)\\1\\s*,\\s*(${QUOTE})(.*?)\\3`, 'g');
const LITERAL = /(?<![\w-])(?:\d*\.?\d+m?s\b|ease(?:-in|-out|-in-out)?\b|linear\b|step-start\b|step-end\b|cubic-bezier\(|steps\()/;
const LOCAL_LITERAL = /(?<![\w-])(?:\d*\.?\d+m?s\b|cubic-bezier\(|steps\()/;
const MOTION_TOKEN = /(--(?:duration|ease)-[a-z0-9-]+)\s*:\s*([^;}]+)/g;
const DURATION = /^\d*\.?\d+m?s$/;
const EASING = /^(?:linear|ease(?:-in|-out|-in-out)?|step-start|step-end|cubic-bezier\(.*\)|steps\(.*\))$/;
const FIX = 'Fix: use var(--duration-*) and var(--ease-*) from packages/view/src/tokens.css.';

const lineAt = (text, index) => text.slice(0, index).split('\n').length;

function motionTokens() {
  let text;
  try {
    text = readFileSync(join(projectRoot, TOKENS), 'utf8');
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
    const start = value.indexOf('var(', at);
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

function offence(rawValue, tokens) {
  const trimmed = rawValue.trim();
  if (trimmed === 'none') return null;
  const { parts, rest } = varsIn(trimmed);
  const wrong = parts.map((part) => wrongReference(part, tokens)).find(Boolean);
  if (wrong) return wrong;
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
  for (const m of text.matchAll(CSS_VALUE)) judge(file, text, m.index + m[0].indexOf(m[1]), m[1], offence(m[2], tokens));
  for (const m of text.matchAll(CSS_LOCAL)) judge(file, text, m.index + m[0].indexOf(m[1]), m[1], localOffence(m[1], m[2], tokens));
}

function assignedOffence(rawValue, tokens) {
  const value = rawValue.trim();
  const quoted = /^(['"`])(.*)\1$/.exec(value);
  if (quoted) return offence(quoted[2], tokens);
  return `'${value}' cannot be read as a token`;
}

function checkScript(file, text, tokens) {
  for (const m of text.matchAll(JS_VALUE)) {
    const why = m[6] === undefined ? offence(m[5], tokens) : `the value '${m[6]}' is not a token`;
    judge(file, text, m.index, m[1] ?? m[3], why);
  }
  for (const m of text.matchAll(JS_LOCAL)) judge(file, text, m.index, m[2], localOffence(m[2], m[4], tokens));
  for (const m of text.matchAll(JS_ASSIGN)) judge(file, text, m.index, m[1] ?? m[3], assignedOffence(m[4], tokens));
  for (const m of text.matchAll(JS_SET)) {
    const why = m[2].startsWith('--') ? localOffence(m[2], m[4], tokens) : offence(m[4], tokens);
    judge(file, text, m.index, m[2], why);
  }
}

const inScope = files.filter((file) => IN_SCOPE.test(file));
const tokens = inScope.length > 0 ? motionTokens() : new Map();
for (const file of inScope) {
  const text = readFileSync(join(projectRoot, file), 'utf8');
  if (file === TOKENS) checkTokensFile(file, text);
  else if (file.endsWith('.css')) checkCss(file, text, tokens);
  else checkScript(file, text, tokens);
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-f2d7', kind: 'deterministic', findings }));
