// @paqad-rule-script
// rule_id: RL-8b44
// source: docs/instructions/rules/baori/writing.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "A '#' followed only by digits after a space, bracket, comma or colon that is not an issue or PR number."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const EXT = /\.(ts|go|md|mjs|js|ya?ml|json)$/i;
const SKIP_FILE = /(^|\/)(node_modules|dist|\.git)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\/|(^|\/)package-lock\.json$/;
const OWNED = /^(\.paqad|\.claude|\.codex|\.idea)\/|^(AGENTS|CLAUDE)\.md$|^docs\/instructions\/rules\/(_shared|coding|content|security)\/|^docs\/instructions\/rules\/(rule-script-map|module-map)\.yml$|^docs\/instructions\/workflows\//;
// '#' plus digits at line start or after a space, bracket, comma or colon.
const RE = /(^|[\s(\[,:])#(\d+)\b/g;
// A 3 or 6 digit value on a line that sets a colour is a CSS colour, not a number.
const COLOUR_LINE = /\b(colou?r|background|border|fill|stroke|outline|shadow)\b/i;

for (const file of files) {
  if (!EXT.test(file) || SKIP_FILE.test(file) || OWNED.test(file)) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  if (text.includes('\u0000')) continue;
  text.split('\n').forEach((line, i) => {
    for (const m of line.matchAll(RE)) {
      if ((m[2].length === 3 || m[2].length === 6) && COLOUR_LINE.test(line)) continue;
      findings.push({
        file,
        line: i + 1,
        message: `Issue or pull request number '#${m[2]}' in the text. Fix: remove it and say what the change does; that history lives in git and the tracker.`,
        severity: 'high',
      });
    }
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-8b44', kind: 'deterministic', findings }));
