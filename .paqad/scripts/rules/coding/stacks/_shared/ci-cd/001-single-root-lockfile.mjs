// @paqad-rule-script
// rule_id: RL-3d8c
// source: docs/instructions/rules/coding/stacks/_shared/ci-cd.md
// kind: deterministic
// scope: whole-tree
// runtime: node
// false_positive_surface: "A lockfile kept on purpose inside a fixture or vendored project outside node_modules."
import { existsSync, readFileSync } from 'node:fs';
import { basename, join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SKIP_FILE = /(^|\/)(node_modules|dist|\.git)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\//;
const OWNED = /^(\.paqad|\.claude|\.codex|\.idea)\//;
const OTHER_LOCKS = new Set(['pnpm-lock.yaml', 'yarn.lock', 'bun.lockb', 'bun.lock', 'npm-shrinkwrap.json']);

for (const file of files) {
  if (SKIP_FILE.test(file) || OWNED.test(file)) continue;
  const name = basename(file);
  if (OTHER_LOCKS.has(name)) {
    findings.push({
      file,
      message: `Second lockfile '${file}' next to the root package-lock.json. Fix: delete it and install with npm from the root so CI and local builds resolve one lockfile.`,
      severity: 'high',
    });
  } else if (name === 'package-lock.json' && file !== 'package-lock.json') {
    findings.push({
      file,
      message: `Nested lockfile '${file}' inside a workspace. Fix: delete it and run npm install at the root; the workspaces share the root package-lock.json.`,
      severity: 'high',
    });
  }
}

// The root that declares the packages must carry the one lockfile.
if (files.length > 0 && existsSync(join(projectRoot, 'package.json')) && !existsSync(join(projectRoot, 'package-lock.json'))) {
  findings.push({
    file: 'package.json',
    message: 'The root has a package.json but no package-lock.json. Fix: run npm install at the root and commit package-lock.json.',
    severity: 'high',
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-3d8c', kind: 'deterministic', findings }));
