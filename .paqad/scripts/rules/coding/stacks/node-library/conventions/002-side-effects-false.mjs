// @paqad-rule-script
// rule_id: RL-98fd
// source: docs/instructions/rules/coding/stacks/node-library/conventions.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "A package that runs code on import; it lists those files in a sideEffects array, which this script accepts."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
// Libraries only: examples/ are applications.
const LIBRARY_MANIFEST = /^packages\/[^/]+\/package\.json$/;

for (const file of files) {
  if (!LIBRARY_MANIFEST.test(file)) continue;
  let text; let pkg;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); pkg = JSON.parse(text); } catch { continue; }
  const value = pkg?.sideEffects;
  if (value === false || Array.isArray(value)) continue;
  const at = text.split('\n').findIndex((l) => /"sideEffects"\s*:/.test(l));
  findings.push({
    file,
    line: at >= 0 ? at + 1 : 1,
    message: value === undefined
      ? `Library '${pkg.name ?? file}' does not declare sideEffects. Fix: add "sideEffects": false to ${file} so bundlers can drop unused modules.`
      : `Library '${pkg.name ?? file}' sets sideEffects to ${JSON.stringify(value)}. Fix: set "sideEffects": false, or list only the files that run code on import in an array.`,
    severity: 'high',
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-98fd', kind: 'deterministic', findings }));
