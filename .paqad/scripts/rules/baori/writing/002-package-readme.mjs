// @paqad-rule-script
// rule_id: RL-bd6f
// source: docs/instructions/rules/baori/writing.md
// kind: deterministic
// scope: whole-tree
// runtime: node
// false_positive_surface: "A README that installs through another documented command or links its docs another way."
import { existsSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const PKG_DIR = /^((?:packages|examples)\/[^/]+)\//;
const SKIP_FILE = /(^|\/)(node_modules|dist|\.git)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\//;
const INSTALL = /\bnpm\s+(install|i)\b/;
const FENCE = /^\s*(```|~~~)/m;
const LINK = /\[[^\]]+\]\([^)\s]+\)|https?:\/\/\S+/;

// Every package directory any listed file sits in.
const dirs = new Set();
for (const file of files) {
  if (SKIP_FILE.test(file)) continue;
  const m = PKG_DIR.exec(file);
  if (m) dirs.add(m[1]);
}

for (const dir of [...dirs].sort()) {
  if (!existsSync(join(projectRoot, dir, 'package.json'))) continue;
  const readmePath = `${dir}/README.md`;
  let text;
  try { text = readFileSync(join(projectRoot, readmePath), 'utf8'); } catch {
    findings.push({
      file: `${dir}/package.json`,
      message: `Package '${dir}' has no README.md. Fix: add ${readmePath} with an npm install line, one fenced code example and a link to its docs.`,
      severity: 'high',
    });
    continue;
  }
  const missing = [];
  if (!INSTALL.test(text)) missing.push(['no install line', 'add a line such as `npm install <package name>`']);
  if (!FENCE.test(text)) missing.push(['no code example', 'add one fenced code block that shows the package in use']);
  if (!LINK.test(text)) missing.push(['no link to its docs', 'add a markdown link to the package docs']);
  for (const [what, fix] of missing) {
    findings.push({ file: readmePath, line: 1, message: `README for '${dir}' has ${what}. Fix: ${fix}.`, severity: 'high' });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-bd6f', kind: 'deterministic', findings }));
