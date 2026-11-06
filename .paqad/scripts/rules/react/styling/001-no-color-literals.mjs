// @paqad-rule-script
// rule_id: RL-cc6b
// source: docs/instructions/rules/react/styling.md
// kind: deterministic
// scope: changed-files
// runtime: node
// false_positive_surface: "A text mentioning a color in a string or comment is flagged. A hex-shaped link anchor, url(#id) and a CSS id selector are not."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const IN_SCOPE = /^packages\/view\/src\/.*\.(ts|tsx|js|jsx|mjs|css)$/;
const TOKENS = 'packages/view/src/tokens.css';
const HEX = /#(?:[0-9a-f]{8}|[0-9a-f]{6}|[0-9a-f]{3,4})(?![0-9a-z_-])/gi;
const FUNCTION = /\b(?:rgba?|hsla?)\s*\(/gi;
const NOT_A_COLOR_BEFORE = /(?:\b(?:href|to|hash|xlinkHref)\s*[=:]\s*\{?\s*["'`]?|url\(\s*["']?)$/;
const SELECTOR_AFTER = /^[^;:{}]*\{/;

function isColorHex(line, match, css) {
  if (NOT_A_COLOR_BEFORE.test(line.slice(0, match.index))) return false;
  return !(css && SELECTOR_AFTER.test(line.slice(match.index + match[0].length)));
}

for (const file of files) {
  if (!IN_SCOPE.test(file) || file === TOKENS) continue;
  const css = file.endsWith('.css');
  readFileSync(join(projectRoot, file), 'utf8').split('\n').forEach((line, i) => {
    const hexes = [...line.matchAll(HEX)].filter((m) => isColorHex(line, m, css));
    for (const m of [...hexes, ...line.matchAll(FUNCTION)]) {
      findings.push({
        file,
        line: i + 1,
        message: `Color literal '${m[0]}' outside tokens.css. Fix: use a color token from packages/view/src/tokens.css.`,
        severity: 'high',
      });
    }
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-cc6b', kind: 'deterministic', findings }));
