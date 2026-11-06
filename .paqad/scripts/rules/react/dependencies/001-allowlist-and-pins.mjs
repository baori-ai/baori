// @paqad-rule-script
// rule_id: RL-4af6
// source: docs/instructions/rules/react/dependencies.md
// kind: deterministic
// scope: changed-files
// runtime: node
// false_positive_surface: "Reads packages/view/package.json only; a package listed in the root manifest is seen when the view imports it, by styling/003-imports-allowed.mjs. An exact version with a prerelease or build tag passes; an npm alias or a url of any kind does not, in any field. devDependencies are checked against the build tool allowlist and need no exact pin, but a dev spec holding a colon or a slash is refused. overrides and resolutions are not read."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const MANIFEST = /(^|\/)packages\/view\/package\.json$/;
const ALLOWED = ['react', 'react-dom', '@dagrejs/dagre'];
const DEV_ALLOWED = ['esbuild', 'typescript', 'tsx', '@types/node', '@types/react', '@types/react-dom'];
const FIELDS = ['dependencies', 'peerDependencies', 'optionalDependencies'];
const EXACT = /^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$/;
const NOT_THE_REGISTRY = /[:/]/;
const INTERNAL = /^@baori\//;

for (const file of files) {
  if (!MANIFEST.test(file)) continue;
  const text = readFileSync(join(projectRoot, file), 'utf8');
  const manifest = JSON.parse(text);
  const lines = text.split('\n');
  for (const [name, version] of Object.entries(manifest.devDependencies ?? {})) {
    if (INTERNAL.test(name)) continue;
    const line = lines.findIndex((l) => l.includes(`"${name}"`)) + 1;
    if (!DEV_ALLOWED.includes(name)) {
      findings.push({
        file,
        line,
        message: `'${name}' in devDependencies is outside the build tool allowlist of ${DEV_ALLOWED.join(', ')}. Adding it needs a ruling from the owner.`,
        severity: 'high',
      });
    } else if (NOT_THE_REGISTRY.test(version)) {
      findings.push({
        file,
        line,
        message: `'${name}' in devDependencies is at '${version}', which is not the package from the registry. Fix: use a version or range of ${name} itself.`,
        severity: 'high',
      });
    }
  }
  for (const field of FIELDS) {
    for (const [name, version] of Object.entries(manifest[field] ?? {})) {
      if (INTERNAL.test(name)) continue;
      const line = lines.findIndex((l) => l.includes(`"${name}"`)) + 1;
      const add = (message) => findings.push({ file, line, message, severity: 'high' });
      if (!ALLOWED.includes(name)) {
        add(`'${name}' in ${field} is outside the allowlist of ${ALLOWED.join(', ')}. Adding it needs a ruling from the owner.`);
      }
      if (!EXACT.test(version)) {
        add(`'${name}' in ${field} is at '${version}', not an exact version. Fix: pin it exact, such as 19.0.0.`);
      }
    }
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-4af6', kind: 'deterministic', findings }));
