// @paqad-rule-script
// rule_id: RL-f2d7
// source: docs/instructions/rules/react/motion.md
// kind: deterministic
// scope: changed-files
// runtime: node
// false_positive_surface: "Reads CSS declarations and object properties by name in the view source. Timing passed to element.animate() is not seen."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const IN_SCOPE = /^packages\/view\/src\/.*\.(ts|tsx|js|jsx|mjs|css)$/;
const TOKENS = 'packages/view/src/tokens.css';
const CSS_VALUE = /(?:^|[;{\s])((?:transition|animation)(?:-duration|-delay|-timing-function)?)\s*:\s*([^;}]+)/g;
const JS_VALUE = /\b((?:transition|animation)(?:Duration|Delay|TimingFunction)?)\s*:\s*(['"`])(.*?)\2/g;
const LITERAL = /(?<![\w-])(?:\d*\.?\d+m?s\b|ease(?:-in|-out|-in-out)?\b|linear\b|step-start\b|step-end\b|cubic-bezier\(|steps\()/;
const TOKEN = /var\(--/;
const NONE = /^none$/;

function offends(rawValue) {
  const value = rawValue.replace(/var\([^)]*\)/g, (reference) => reference.replace(/[\d.]+m?s/g, ''));
  if (NONE.test(rawValue.trim())) return false;
  return LITERAL.test(value) || !TOKEN.test(rawValue);
}

const lineAt = (text, index) => text.slice(0, index).split('\n').length;

for (const file of files) {
  if (!IN_SCOPE.test(file) || file === TOKENS) continue;
  const text = readFileSync(join(projectRoot, file), 'utf8');
  const css = file.endsWith('.css');
  for (const m of text.matchAll(css ? CSS_VALUE : JS_VALUE)) {
    const value = css ? m[2] : m[3];
    if (!offends(value)) continue;
    findings.push({
      file,
      line: lineAt(text, m.index + m[0].indexOf(m[1])),
      message: `${m[1]} is '${value.trim()}', not a token. Fix: use var(--duration-*) and var(--ease-*) from packages/view/src/tokens.css.`,
      severity: 'high',
    });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-f2d7', kind: 'deterministic', findings }));
