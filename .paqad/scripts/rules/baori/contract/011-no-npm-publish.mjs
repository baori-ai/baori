// @paqad-rule-script
// rule_id: RL-720d
// source: docs/instructions/rules/baori/contract.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Reads workflow files under .github/workflows, every package.json and the scripts and hooks under scripts/ and .githooks/, and flags any npm, pnpm or yarn publish and npm dist-tag. A publish command built from pieces at run time, or held in a file outside those paths, is not seen."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const IN_SCOPE = /^(?:\.github\/workflows\/[^/]+\.ya?ml|(?:.*\/)?package\.json|scripts\/.+\.(?:mjs|js|cjs|sh)|\.githooks\/[^/]+)$/;
const PUBLISH = /\b(?:npm|pnpm|yarn)\s+(?:publish|dist-tag)\b/g;
for (const file of files) {
  if (!IN_SCOPE.test(file) || file.includes('node_modules/')) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  for (const m of text.matchAll(PUBLISH)) {
    findings.push({ file, line: text.slice(0, m.index).split('\n').length, severity: 'high', message: `${file} runs '${m[0]}'. Fix: contract artifacts never go to the public npm registry; ship them as tarballs on a contract-v<version> tag with npm run contract:pack.` });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-720d', kind: 'deterministic', findings }));
