// @paqad-rule-script
// rule_id: RL-720d
// source: docs/instructions/rules/baori/contract.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Reads workflow files under .github/workflows, every package.json and the scripts and hooks under scripts/ and .githooks/, and flags any npm, pnpm or yarn publish and npm dist-tag outside the one npm release path: .github/workflows/npm-release.yml (environment npm-publish, id-token: write, no npm token) and scripts/npm-release.mjs with scripts/npm-release/. A publish command built from pieces at run time, or held in a file outside those paths, is not seen."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const IN_SCOPE = /^(?:\.github\/workflows\/[^/]+\.ya?ml|(?:.*\/)?package\.json|scripts\/.+\.(?:mjs|js|cjs|sh)|\.githooks\/[^/]+)$/;
const RELEASE_WORKFLOW = '.github/workflows/npm-release.yml';
const RELEASE_SCRIPT = /^scripts\/npm-release(?:\.mjs|\/.+\.mjs)$/;
const TOKEN = /\b(?:NPM_TOKEN|NODE_AUTH_TOKEN|_authToken)\b/;
const PUBLISH = /\b(?:npm|pnpm|yarn)\s+(?:publish|dist-tag)\b/g;
for (const file of files) {
  if (!IN_SCOPE.test(file) || file.includes('node_modules/')) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  if (RELEASE_SCRIPT.test(file)) continue;
  if (file === RELEASE_WORKFLOW) {
    const missing = [];
    if (!/^\s*environment:\s*npm-publish\s*$/m.test(text)) missing.push('environment: npm-publish');
    if (!/^\s*id-token:\s*write\s*$/m.test(text)) missing.push('id-token: write');
    if (TOKEN.test(text)) missing.push('no npm token (remove NPM_TOKEN, NODE_AUTH_TOKEN and _authToken)');
    if (missing.length > 0) {
      findings.push({ file, line: 1, severity: 'high', message: `${file} publishes to npm without ${missing.join(', ')}. Fix: publish only from the npm-publish environment with id-token: write and the npm trusted publisher, and store no npm token.` });
    }
    continue;
  }
  for (const m of text.matchAll(PUBLISH)) {
    findings.push({ file, line: text.slice(0, m.index).split('\n').length, severity: 'high', message: `${file} runs '${m[0]}'. Fix: npm publishing runs only from .github/workflows/npm-release.yml through scripts/npm-release.mjs; contract artifacts also ship as tarballs on a contract-v<version> tag with npm run contract:pack.` });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-720d', kind: 'deterministic', findings }));
