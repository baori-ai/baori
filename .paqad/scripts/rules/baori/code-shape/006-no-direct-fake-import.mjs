// @paqad-rule-script
// rule_id: RL-0d75
// source: docs/instructions/rules/baori/code-shape.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Reads import and export statements as text, so one of a fakes path written inside a string or a comment of a tool file is reported too."
import { readFileSync } from 'node:fs';
import { dirname, join, normalize } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const TOOL = /(^|\/)app\/(.*\/)?tools\/[^/]+\.ts$/;
const SKIP = /(^|\/)(node_modules|dist)\/|(^|\/)test\/__fixtures__\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\/|^(\.paqad|\.claude|\.codex|\.idea)\//;
const STATEMENT = /(?:^|[;}\n])\s*(?:import|export)\s+(type\s+)?([^'";]*?)\s*from\s*['"](\.{1,2}\/[^'"]+)['"]/g;
const SIDE_EFFECT = /(?:^|[;}\n])\s*import\s*['"](\.{1,2}\/[^'"]+)['"]/g;
const DYNAMIC = /\bimport\s*\(\s*['"](\.{1,2}\/[^'"]+)['"]/g;
const KEYWORD = /\b(import|export)\b/;
const FAKES = /(^|\/)app\/fakes\//;

const onlyTypes = (names) => {
  const inner = /^\{([^}]*)\}$/.exec(names.trim());
  if (inner === null) return false;
  const parts = inner[1].split(',').map((part) => part.trim()).filter((part) => part !== '');
  return parts.length > 0 && parts.every((part) => part.startsWith('type '));
};

const startOf = (match) => match.index + match[0].search(KEYWORD);

const reachesOf = (text) => [
  ...[...text.matchAll(STATEMENT)].map((m) => ({
    at: startOf(m),
    target: m[3],
    typed: m[1] !== undefined || onlyTypes(m[2]),
  })),
  ...[...text.matchAll(SIDE_EFFECT)].map((m) => ({ at: startOf(m), target: m[1], typed: false })),
  ...[...text.matchAll(DYNAMIC)].map((m) => ({ at: m.index, target: m[1], typed: false })),
];

for (const file of files) {
  if (!TOOL.test(file) || SKIP.test(file)) continue;
  let text;
  try {
    text = readFileSync(join(projectRoot, file), 'utf8');
  } catch (error) {
    if (error.code === 'ENOENT') continue;
    process.stderr.write(`cannot read ${file}: ${error.message}\n`);
    process.exit(2);
  }
  for (const { at, target, typed } of reachesOf(text).sort((a, b) => a.at - b.at)) {
    const reached = normalize(join(dirname(file), target)).split('\\').join('/');
    if (typed || !FAKES.test(reached)) continue;
    findings.push({
      file,
      line: text.slice(0, at).split('\n').length,
      severity: 'high',
      message: `${file} imports ${target} from app/fakes/. Declare the connection on the tool and reach the fake through this.connection('<name>'); a type-only import is fine.`,
    });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-0d75', kind: 'deterministic', findings }));
