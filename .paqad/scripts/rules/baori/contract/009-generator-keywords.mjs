// @paqad-rule-script
// rule_id: RL-aa08
// source: docs/instructions/rules/baori/contract.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Treats every packages/contract/schema/*.json file as an input of generate-types.ts; a schema the generator does not read is held to the same keyword list."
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
const BANNED = new Set(['$anchor', '$dynamicRef', 'prefixItems', 'dependentRequired', 'dependentSchemas', 'unevaluatedItems']);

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
  const lineOf = lineFinder(text);
  walk(doc, (key, root) => {
    if (key === '$id' && root) {
      lineOf(key);
      return;
    }
    if (key !== '$id' && !BANNED.has(key)) return;
    const what = key === '$id' ? '$id inside a subschema' : key;
    findings.push({
      file,
      line: lineOf(key),
      severity: 'high',
      message: `${file} uses ${what}, which generate-types.ts errors on or ignores. Rewrite it with keywords the generator supports, such as $defs with $ref, items, required or if/then.`,
    });
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-aa08', kind: 'deterministic', findings }));
