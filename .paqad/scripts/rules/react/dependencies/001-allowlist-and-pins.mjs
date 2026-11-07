// @paqad-rule-script
// rule_id: RL-4af6
// source: docs/instructions/rules/react/dependencies.md
// kind: deterministic
// scope: changed-files
// runtime: node
// false_positive_surface: "Reads packages/view/package.json, and overrides and resolutions in it and in the root package.json; a package listed in the root manifest is seen when the view imports it, by styling/003-imports-allowed.mjs. An exact version with a prerelease or build tag passes; an npm alias or a url of any kind does not, in any field. devDependencies are checked against the build tool allowlist; vite, playwright and axe-core must be pinned exact there, the others need no exact pin, and a dev spec holding a colon or a slash is refused. An override or resolution of an allowlisted name is a finding at any version and depth, because it changes what a pinned name installs; one of any other name is not read, and neither is pnpm.overrides, since this repository installs with npm."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const MANIFEST = /(^|\/)packages\/view\/package\.json$/;
const ALLOWED = ['react', 'react-dom', '@dagrejs/dagre'];
const DEV_PINNED = ['vite', 'playwright', 'axe-core'];
const DEV_ALLOWED = ['esbuild', 'typescript', 'tsx', '@types/node', '@types/react', '@types/react-dom', ...DEV_PINNED];
const FIELDS = ['dependencies', 'peerDependencies', 'optionalDependencies'];
const EXACT = /^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$/;
const NOT_THE_REGISTRY = /[:/]/;
const INTERNAL = /^@baori\//;
const OVERRIDE_FIELDS = ['overrides', 'resolutions'];
const VERSION_SUFFIX = /(?!^)@[^/@]*$/;

const namesAllowed = (key) => {
  const bare = key.replace(VERSION_SUFFIX, '');
  return ALLOWED.some((name) => bare === name || bare.endsWith(`/${name}`));
};

function overriddenNames(value) {
  if (value === null || typeof value !== 'object') return [];
  return Object.entries(value).flatMap(([key, inner]) => [...(namesAllowed(key) ? [key] : []), ...overriddenNames(inner)]);
}

function checkOverrides(file, manifest, lines) {
  for (const field of OVERRIDE_FIELDS) {
    for (const key of overriddenNames(manifest[field])) {
      findings.push({
        file,
        line: lines.findIndex((l) => l.includes(`"${key}"`)) + 1,
        message: `'${key}' in ${field} of ${file} changes what a pinned name installs. Fix: remove it; the view's pin in packages/view/package.json decides, and anything else needs a ruling from the owner.`,
        severity: 'high',
      });
    }
  }
}

for (const file of files) {
  const isRoot = file === 'package.json';
  if (!isRoot && !MANIFEST.test(file)) continue;
  const text = readFileSync(join(projectRoot, file), 'utf8');
  const manifest = JSON.parse(text);
  const lines = text.split('\n');
  checkOverrides(file, manifest, lines);
  if (isRoot) continue;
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
    } else if (DEV_PINNED.includes(name) && !EXACT.test(version)) {
      findings.push({
        file,
        line,
        message: `'${name}' in devDependencies is at '${version}', not an exact version. Fix: pin it exact, such as 1.2.3.`,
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
