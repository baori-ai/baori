// @paqad-rule-script
// rule_id: RL-03f6
// source: docs/instructions/rules/baori/contract.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const MAPS = new Set(['properties', 'patternProperties', '$defs', 'definitions', 'dependentSchemas']);
const LISTS = new Set(['allOf', 'anyOf', 'oneOf', 'prefixItems']);
const SINGLES = new Set(['items', 'additionalItems', 'additionalProperties', 'unevaluatedProperties', 'unevaluatedItems', 'not', 'if', 'then', 'else', 'contains', 'propertyNames']);
const walk = (node, visit, root = true) => {
  if (!node || typeof node !== 'object' || Array.isArray(node)) return;
  for (const [key, value] of Object.entries(node)) {
    visit(key, root);
    if (MAPS.has(key) && value && typeof value === 'object' && !Array.isArray(value)) {
      for (const child of Object.values(value)) walk(child, visit, false);
    } else if (LISTS.has(key) && Array.isArray(value)) {
      for (const child of value) walk(child, visit, false);
    } else if (SINGLES.has(key)) {
      if (Array.isArray(value)) for (const child of value) walk(child, visit, false);
      else walk(value, visit, false);
    }
  }
};
const lineFinder = (text) => {
  const lines = text.split('\n');
  const seen = new Map();
  return (key) => {
    const skip = seen.get(key) ?? 0;
    seen.set(key, skip + 1);
    let count = 0;
    for (let i = 0; i < lines.length; i++) {
      if (!lines[i].includes(`"${key}"`)) continue;
      if (count === skip) return i + 1;
      count++;
    }
    return 1;
  };
};

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SCHEMA = /^packages\/contract\/schema\/[^/]+\.json$/;

for (const file of files) {
  if (!SCHEMA.test(file)) continue;
  let text;
  try {
    text = readFileSync(join(projectRoot, file), 'utf8');
  } catch (error) {
    if (error.code === 'ENOENT') continue;
    process.stderr.write(`cannot read ${file}: ${error.message}\n`);
    process.exit(2);
  }
  let doc;
  try {
    doc = JSON.parse(text);
  } catch {
    findings.push({ file, line: 1, severity: 'high', message: `${file} is not valid JSON, so this rule cannot read it. Correct the JSON.` });
    continue;
  }
  const used = new Set();
  walk(doc, (key) => {
    if (key === '$defs' || key === 'definitions') used.add(key);
  });
  if (used.size < 2) continue;
  findings.push({
    file,
    line: lineFinder(text)('definitions'),
    severity: 'high',
    message: `${file} uses both $defs and definitions. Move every entry under definitions into $defs and point each $ref at #/$defs/.`,
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-03f6', kind: 'deterministic', findings }));
