// @paqad-rule-script
// rule_id: RL-067b
// source: docs/instructions/rules/baori/contract.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SCHEMA = /^packages\/contract\/schema\/([^/]+?)(\.schema)?\.json$/;
const DIALECT = 'https://json-schema.org/draft/2020-12/schema';
const lineOf = (lines, key) => (lines.findIndex((l) => l.includes(`"${key}"`)) + 1) || 1;
for (const file of files) {
  const m = SCHEMA.exec(file);
  if (!m) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  let doc;
  try { doc = JSON.parse(text); } catch { findings.push({ file, line: 1, severity: 'high', message: `${file} is not valid JSON, so this rule cannot read it. Fix: correct the JSON.` }); continue; }
  if (!doc || typeof doc !== 'object' || Array.isArray(doc)) continue;
  const lines = text.split('\n');
  const id = `https://baori.ai/schema/${m[1]}.json`;
  if (doc.$schema !== DIALECT) {
    const found = doc.$schema === undefined ? 'has no "$schema"' : `has "$schema" ${JSON.stringify(doc.$schema)}`;
    findings.push({ file, line: lineOf(lines, '$schema'), severity: 'high', message: `${file} ${found}. Fix: set "$schema" to "${DIALECT}" at the top of the schema.` });
  }
  if (doc.$id !== id) {
    const found = doc.$id === undefined ? 'has no "$id"' : `has "$id" ${JSON.stringify(doc.$id)}`;
    findings.push({ file, line: lineOf(lines, '$id'), severity: 'high', message: `${file} ${found}. Fix: set "$id" to "${id}", named after the file.` });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-067b', kind: 'deterministic', findings }));
