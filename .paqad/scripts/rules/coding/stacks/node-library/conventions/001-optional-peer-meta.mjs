// @paqad-rule-script
// rule_id: RL-e536
// source: docs/instructions/rules/coding/stacks/node-library/conventions.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "A library that cannot work without a peer; the rule then does not apply and the finding is dismissed."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SKIP_FILE = /(^|\/)(node_modules|dist|\.git)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\//;
const OWNED = /^(\.paqad|\.claude|\.codex|\.idea)\//;

for (const file of files) {
  if (!/(^|\/)package\.json$/.test(file) || SKIP_FILE.test(file) || OWNED.test(file)) continue;
  let text; let pkg;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  try { pkg = JSON.parse(text); } catch { findings.push({ file: file, line: 1, severity: 'high', message: `${file} is not valid JSON, so this rule cannot read it. Fix: correct the JSON.` }); continue; }
  const peers = pkg?.peerDependencies;
  if (!peers || typeof peers !== 'object') continue;
  const meta = pkg.peerDependenciesMeta ?? {};
  const lines = text.split('\n');
  const peerStart = lines.findIndex((l) => /"peerDependencies"\s*:/.test(l));
  for (const name of Object.keys(peers)) {
    if (meta[name]?.optional === true) continue;
    const found = lines.findIndex((l, i) => i >= peerStart && l.includes(`"${name}"`));
    findings.push({
      file,
      line: (found >= 0 ? found : Math.max(peerStart, 0)) + 1,
      message: `Peer dependency '${name}' has no peerDependenciesMeta entry with optional: true. Fix: add "peerDependenciesMeta": { "${name}": { "optional": true } } to this package.json.`,
      severity: 'high',
    });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-e536', kind: 'deterministic', findings }));
