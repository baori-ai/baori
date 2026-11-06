// @paqad-rule-script
// rule_id: RL-c21b
// source: docs/instructions/rules/baori/framework-surface.md
// kind: deterministic
// scope: changed-files
// runtime: node
// false_positive_surface: "Cannot judge whether files lists only what the package ships; it checks that files is an array. engines.node is compared with the root package.json read from projectRoot, and only checked for presence when the root has none."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const PKG = /^packages\/[^/]+\/package\.json$/;
const readJson = (rel) => {
  let text;
  try { text = readFileSync(join(projectRoot, rel), 'utf8'); } catch (error) { if (error.code === 'ENOENT') return null; process.stderr.write(`cannot read ${rel}: ${error.message}\n`); process.exit(2); }
  try { return JSON.parse(text); } catch { findings.push({ file: rel, line: 1, severity: 'high', message: `${rel} is not valid JSON, so this rule cannot read it. Fix: correct the JSON.` }); return null; }
};
const rootNode = readJson('package.json')?.engines?.node;

for (const file of files) {
  if (!PKG.test(file)) continue;
  let text, pkg;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  try { pkg = JSON.parse(text); } catch { findings.push({ file, line: 1, severity: 'high', message: `${file} is not valid JSON, so this rule cannot read it. Fix: correct the JSON.` }); continue; }
  if (!pkg || typeof pkg !== 'object' || Array.isArray(pkg)) continue;
  const lines = text.split('\n');
  const lineOf = (key) => (lines.findIndex((l) => l.includes(`"${key}"`)) + 1) || 1;
  const add = (key, message) => findings.push({ file, line: lineOf(key), severity: 'high', message });
  if (pkg.type !== 'module') {
    add('type', `${file} has ${pkg.type === undefined ? 'no "type"' : `"type": ${JSON.stringify(pkg.type)}`}. Fix: set "type": "module"; every Baori package is ESM only.`);
  }
  if (pkg.exports === undefined || pkg.exports === null) {
    add('name', `${file} has no "exports" field. Fix: add "exports" mapping "." to its types and import entry points.`);
  }
  if (typeof pkg.types !== 'string' || pkg.types === '') {
    add('name', `${file} has no "types" field. Fix: add "types" pointing at the package's .d.ts entry, for example "./dist/index.d.ts".`);
  }
  const node = pkg.engines?.node;
  if (typeof rootNode === 'string' && node !== rootNode) {
    add(node === undefined ? 'name' : 'engines', `${file} has engines.node ${node === undefined ? 'missing' : JSON.stringify(node)} but the root package.json has ${JSON.stringify(rootNode)}. Fix: set engines.node to ${JSON.stringify(rootNode)}.`);
  } else if (typeof rootNode !== 'string' && typeof node !== 'string') {
    add('name', `${file} has no engines.node. Fix: add engines.node with the same value as the root package.json.`);
  }
  if (!Array.isArray(pkg.files)) {
    add(pkg.files === undefined ? 'name' : 'files', `${file} has no "files" array. Fix: add "files" listing only what the package ships, for example ["dist", "README.md"].`);
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-c21b', kind: 'deterministic', findings }));
