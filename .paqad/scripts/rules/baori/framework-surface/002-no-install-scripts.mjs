// @paqad-rule-script
// rule_id: RL-036d
// source: docs/instructions/rules/baori/framework-surface.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SKIP = /(^|\/)(node_modules|dist)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\/|^(\.paqad|\.claude|\.codex|\.idea)\/|^docs\/instructions\/(rules\/(_shared|coding|content|security)|workflows)\//;
const HOOKS = ['preinstall', 'install', 'postinstall'];
for (const file of files) {
  if (SKIP.test(file) || !/(^|\/)package\.json$/.test(file)) continue;
  let text, pkg;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  try { pkg = JSON.parse(text); } catch { findings.push({ file, line: 1, severity: 'high', message: `${file} is not valid JSON, so this rule cannot read it. Fix: correct the JSON.` }); continue; }
  const scripts = pkg && typeof pkg.scripts === 'object' && !Array.isArray(pkg.scripts) ? pkg.scripts : {};
  const lines = text.split('\n');
  for (const hook of HOOKS) {
    if (!Object.hasOwn(scripts, hook)) continue;
    const at = lines.findIndex((l) => new RegExp(`"${hook}"\\s*:`).test(l));
    findings.push({
      file,
      line: at + 1 || 1,
      severity: 'high',
      message: `${file} has a "${hook}" script. Fix: remove it and move the step into a named script such as "setup" that a person runs on purpose, so installing a Baori package never runs code.`,
    });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-036d', kind: 'deterministic', findings }));
