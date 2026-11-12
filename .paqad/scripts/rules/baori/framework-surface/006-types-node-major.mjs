// @paqad-rule-script
// rule_id: RL-2a56
// source: docs/instructions/rules/baori/framework-surface.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "A package that declares @types/node but has no engines.node of its own is not checked."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const lowest = (range) => {
  if (typeof range !== 'string') return null;
  const text = range.trim();
  if (/^(workspace|file|link|npm|git|github|https?):/.test(text) || /^[\w-]+\/[\w.-]+/.test(text)) return null;
  let best = null;
  for (const alternative of text.split('||')) {
    let low = [0, 0, 0];
    for (const part of alternative.trim().split(/\s+/)) {
      if (part === '' || part.startsWith('<')) continue;
      const m = /^(?:\^|~|>=|>|=)?v?(\d+|x|X|\*)(?:\.(\d+|x|X|\*))?(?:\.(\d+|x|X|\*))?/.exec(part);
      if (!m) continue;
      low = [m[1], m[2], m[3]].map((n) => (n === undefined || !/^\d+$/.test(n) ? 0 : Number(n)));
      break;
    }
    if (best === null || compare(low, best) < 0) best = low;
  }
  return best;
};
const compare = (a, b) => a[0] - b[0] || a[1] - b[1] || a[2] - b[2];
const lineOfDep = (lines, name, range) => {
  const at = lines.findIndex((l) => l.includes(`"${name}"`) && l.includes(JSON.stringify(range)));
  return at === -1 ? 1 : at + 1;
};

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const MANIFEST = /(^|\/)package\.json$/;
const SKIP = /(^|\/)node_modules\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\//;
const SECTIONS = ['dependencies', 'devDependencies', 'peerDependencies', 'optionalDependencies'];

for (const file of files) {
  if (!MANIFEST.test(file) || SKIP.test(file)) continue;
  let text;
  try {
    text = readFileSync(join(projectRoot, file), 'utf8');
  } catch (error) {
    if (error.code === 'ENOENT') continue;
    process.stderr.write(`cannot read ${file}: ${error.message}\n`);
    process.exit(2);
  }
  let pkg;
  try {
    pkg = JSON.parse(text);
  } catch {
    continue;
  }
  const engine = lowest(pkg?.engines?.node);
  if (engine === null) continue;
  const lines = text.split('\n');
  for (const section of SECTIONS) {
    const range = pkg?.[section]?.['@types/node'];
    const low = lowest(range);
    if (low === null || low[0] === engine[0]) continue;
    findings.push({
      file,
      line: lineOfDep(lines, '@types/node', range),
      severity: 'high',
      message: `${file} pins @types/node ${range} in ${section} while engines.node starts at Node ${engine[0]}. Set @types/node to "^${engine[0]}.0.0" so the types match the lowest supported Node.`,
    });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-2a56', kind: 'deterministic', findings }));
