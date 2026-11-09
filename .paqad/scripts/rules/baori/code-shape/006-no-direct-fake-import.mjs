// @paqad-rule-script
// rule_id: RL-0d75
// source: docs/instructions/rules/baori/code-shape.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Reads import lines as text, so an import of a fakes path written inside a string or a comment of a tool file is reported too."
import { readFileSync } from 'node:fs';
import { dirname, join, normalize } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const TOOL = /(^|\/)app\/(.*\/)?tools\/[^/]+\.ts$/;
const SKIP = /(^|\/)(node_modules|dist)\/|(^|\/)test\/__fixtures__\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\/|^(\.paqad|\.claude|\.codex|\.idea)\//;
const IMPORT = /^\s*import\s+(type\s+)?([^'"]*?)\s*from\s*['"](\.{1,2}\/[^'"]+)['"]|\bimport\s*\(\s*['"](\.{1,2}\/[^'"]+)['"]/;
const FAKES = /(^|\/)app\/fakes\//;

const onlyTypes = (names) => {
  const inner = /^\{([^}]*)\}$/.exec(names.trim());
  if (inner === null) return false;
  const parts = inner[1].split(',').map((part) => part.trim()).filter((part) => part !== '');
  return parts.length > 0 && parts.every((part) => part.startsWith('type '));
};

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
  text.split('\n').forEach((line, i) => {
    const found = IMPORT.exec(line);
    if (found === null) return;
    const target = found[3] ?? found[4];
    const typed = found[1] !== undefined || (found[2] !== undefined && onlyTypes(found[2]));
    const reached = normalize(join(dirname(file), target)).split('\\').join('/');
    if (typed || !FAKES.test(reached)) return;
    findings.push({
      file,
      line: i + 1,
      severity: 'high',
      message: `${file} imports ${target} from app/fakes/. Declare the connection on the tool and reach the fake through this.connection('<name>'); a type-only import is fine.`,
    });
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-0d75', kind: 'deterministic', findings }));
