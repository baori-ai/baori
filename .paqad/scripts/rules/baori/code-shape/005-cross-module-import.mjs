// @paqad-rule-script
// rule_id: RL-268f
// source: docs/instructions/rules/baori/code-shape.md
// kind: heuristic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Reads import paths as text, so an import written inside a string or a template literal could match. It warns only, at low severity, and never stops a compile or a commit."
import { readFileSync } from 'node:fs';
import { dirname, join, normalize } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const FILTER = /\.ts$/;
const KINDS = new Set([
  'agents',
  'steps',
  'tools',
  'approvals',
  'notifications',
  'events',
  'listeners',
  'checkpoints',
  'schemas',
  'prompts',
  'lib',
  'fakes',
  'memory',
  'knowledge',
]);
const SKIP = new RegExp('(^|/)(node_modules|dist)/|^\\.paqad/scripts/rules/.*/__fixtures__/|^(\\.paqad|\\.claude|\\.codex|\\.idea)/|^packages/baori/test/__fixtures__/modules/app/finance/agents/ledger/Ledger\\.ts$');
const UNDER_APP = /^((?:.*\/)?app)\/([^/]+)\/(?:([^/]+)\/)?/;
const IMPORT = /(?:\bfrom\s*|\bimport\s*\(?\s*)['"](\.{1,2}\/[^'"]+)['"]/g;

const moduleOf = (path) => {
  const found = UNDER_APP.exec(path);
  if (!found || KINDS.has(found[2])) return null;
  return { app: found[1], name: found[2], kind: found[3] };
};

const sentence = (file, target, other) => {
  const kind = other.kind ?? '<kind>';
  const base = `${file} imports ${target} from the module ${other.name}. Consider moving it to app/${kind}/, the folder modules share.`;
  if (other.kind !== 'agents') return base;
  return `${base} Moving an agent to app/agents/ removes its plan module and so changes its plan bytes.`;
};

for (const file of files) {
  const own = moduleOf(file);
  if (!FILTER.test(file) || SKIP.test(file) || own === null) continue;
  let text;
  try {
    text = readFileSync(join(projectRoot, file), 'utf8');
  } catch (error) {
    if (error.code === 'ENOENT') continue;
    process.stderr.write(`cannot read ${file}: ${error.message}\n`);
    process.exit(2);
  }
  text.split('\n').forEach((line, i) => {
    for (const [, target] of line.matchAll(IMPORT)) {
      const other = moduleOf(normalize(join(dirname(file), target)).split('\\').join('/'));
      if (other === null || other.app !== own.app || other.name === own.name) continue;
      findings.push({ file, line: i + 1, severity: 'low', message: sentence(file, target, other) });
    }
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-268f', kind: 'heuristic', findings }));
