// @paqad-rule-script
// rule_id: RL-8498
// source: docs/instructions/rules/baori/contract.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Judges the name enum or const of any schema whose type is the const CUSTOM, plus the name consts in its if branches; AG-UI event types are not checked."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SCHEMA = /^packages\/contract\/schema\/[^/]+\.json$/;
const NAME = /^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$/;
const isObj = (n) => n !== null && typeof n === 'object' && !Array.isArray(n);

for (const file of files) {
  if (!SCHEMA.test(file)) continue;
  let text, doc;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  try { doc = JSON.parse(text); } catch { findings.push({ file, line: 1, severity: 'high', message: `${file} is not valid JSON, so this rule cannot read it. Fix: correct the JSON.` }); continue; }
  const lines = text.split('\n');
  const names = new Set();
  // Every name a schema whose type is CUSTOM allows, from its enum, its const and the consts in its branches.
  const fromName = (n) => {
    if (!isObj(n)) return;
    if (Array.isArray(n.enum)) n.enum.forEach((v) => names.add(v));
    if (n.const !== undefined) names.add(n.const);
  };
  const branches = (n) => {
    if (Array.isArray(n)) return n.forEach(branches);
    if (!isObj(n)) return;
    if (isObj(n.properties)) fromName(n.properties.name);
    for (const k of ['allOf', 'anyOf', 'oneOf', 'if', 'then', 'else']) branches(n[k]);
  };
  const walk = (n) => {
    if (Array.isArray(n)) return n.forEach(walk);
    if (!isObj(n)) return;
    if (isObj(n.properties) && isObj(n.properties.type) && n.properties.type.const === 'CUSTOM') branches(n);
    for (const [k, v] of Object.entries(n)) if (!['enum', 'const', 'default', 'examples'].includes(k)) walk(v);
  };
  walk(doc);
  for (const name of names) {
    if (typeof name === 'string' && NAME.test(name)) continue;
    const q = JSON.stringify(name);
    const line = lines.findIndex((l) => l.includes(q)) + 1 || 1;
    const hint = typeof name === 'string' ? name.replace(/([a-z0-9])([A-Z])/g, '$1.$2').replace(/[-_\s]+/g, '.').toLowerCase() : 'area.action';
    findings.push({ file, line, severity: 'high', message: `CUSTOM event name ${q} in ${file} is not lowercase and dotted. Fix: rename it to the area.action form, for example "${hint}", and update the examples and tests that use it.` });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-8498', kind: 'deterministic', findings }));
