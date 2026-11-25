// @paqad-rule-script
// rule_id: RL-067b
// source: docs/instructions/rules/baori/contract.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Reads top-level files in packages/contract/schema. A schema named in LEGACY was published before versioned ids and keeps https://baori.ai/schema/<name>.json for major 1 forever; any other schema, or a legacy one at major 2 or later, uses https://baori.ai/schema/<name>/v<major>.json, and the major must match packages/contract/schema-versions.json when that file lists it. An OpenAPI 3.1 document names its dialect in jsonSchemaDialect instead of $schema."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SCHEMA = /^packages\/contract\/schema\/([^/]+?)(\.schema)?\.json$/;
const DIALECT = 'https://json-schema.org/draft/2020-12/schema';
const VERSIONED = /^https:\/\/baori\.ai\/schema\/([^/]+)\/v([1-9][0-9]*)\.json$/;
// Schemas published with an unversioned $id before versioned ids were ruled (AF-D41, AF-D42).
// Their unversioned $id means major 1 forever; only a breaking change moves them to <name>/v<major>.json.
const LEGACY = new Set([
  'agent', 'approvers', 'brain', 'connections', 'connector', 'controls', 'entries', 'events', 'keys',
  'knowledge-driver', 'learning-settings', 'learning', 'memory-driver', 'models', 'passage', 'picture',
  'pinned', 'plan', 'recorded', 'signin', 'store', 'tools', 'usage', 'verified',
]);
const lineOf = (lines, key) => (lines.findIndex((l) => l.includes(`"${key}"`)) + 1) || 1;
const readVersions = () => {
  try { return JSON.parse(readFileSync(join(projectRoot, 'packages/contract/schema-versions.json'), 'utf8')); } catch { return {}; }
};
const versions = readVersions();
const majorOf = (file) => {
  const entry = versions[file.slice('packages/contract/schema/'.length)];
  const major = typeof entry?.version === 'string' ? Number.parseInt(entry.version, 10) : Number.NaN;
  return Number.isInteger(major) ? major : undefined;
};
const idProblem = (file, name, id) => {
  const plain = `https://baori.ai/schema/${name}.json`;
  if (LEGACY.has(name) && id === plain) return undefined;
  const v = typeof id === 'string' ? VERSIONED.exec(id) : null;
  const known = majorOf(file);
  const want = LEGACY.has(name) ? `"${plain}" (major 1), or "https://baori.ai/schema/${name}/v<major>.json" from major 2` : `"https://baori.ai/schema/${name}/v${known ?? 1}.json"`;
  const found = id === undefined ? 'has no "$id"' : `has "$id" ${JSON.stringify(id)}`;
  if (!v || v[1] !== name) return `${found}. Fix: set "$id" to ${want}, named after the file.`;
  const major = Number(v[2]);
  if (LEGACY.has(name) && major === 1) return `${found}, but ${name} was published as "${plain}", which means major 1 forever. Fix: set "$id" back to "${plain}".`;
  if (known !== undefined && known !== major) return `${found}, but schema-versions.json gives major ${known}. Fix: set "$id" to "https://baori.ai/schema/${name}/v${known}.json", or correct the version.`;
  return undefined;
};
for (const file of files) {
  const m = SCHEMA.exec(file);
  if (!m) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  let doc;
  try { doc = JSON.parse(text); } catch { findings.push({ file, line: 1, severity: 'high', message: `${file} is not valid JSON, so this rule cannot read it. Fix: correct the JSON.` }); continue; }
  if (!doc || typeof doc !== 'object' || Array.isArray(doc)) continue;
  const lines = text.split('\n');
  const openapi = typeof doc.openapi === 'string' && doc.openapi.startsWith('3.1');
  const key = openapi ? 'jsonSchemaDialect' : '$schema';
  if (doc[key] !== DIALECT) {
    const found = doc[key] === undefined ? `has no "${key}"` : `has "${key}" ${JSON.stringify(doc[key])}`;
    findings.push({ file, line: lineOf(lines, key), severity: 'high', message: `${file} ${found}. Fix: set "${key}" to "${DIALECT}" at the top of the ${openapi ? 'OpenAPI document' : 'schema'}.` });
  }
  const problem = idProblem(file, m[1], doc.$id);
  if (problem) findings.push({ file, line: lineOf(lines, '$id'), severity: 'high', message: `${file} ${problem}` });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-067b', kind: 'deterministic', findings }));
