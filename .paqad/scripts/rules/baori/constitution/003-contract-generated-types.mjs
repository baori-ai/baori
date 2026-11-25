// @paqad-rule-script
// rule_id: RL-097f
// source: docs/instructions/rules/baori/constitution.md
// kind: deterministic
// scope: changed-files
// runtime: node
// false_positive_surface: "Part (a) cannot prove types.ts equals the generator output; it checks the header, that every exported name comes from a schema or the generator (generate-types.ts and the files beside it that it imports), and that literal unions and customEventNames match the schema enums. Part (b) accepts any example and any test in the change."
import { readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const TYPES = 'packages/contract/src/types.ts';
const HEADER = '/* Generated from schema/*.json by scripts/generate-types.ts. Do not edit. */';
const REGEN = 'run npm run generate --workspace packages/contract and commit its output instead of editing the file by hand';
const SCHEMA = /^packages\/contract\/schema\/[^/]+\.json$/;
const read = (rel) => { try { return readFileSync(join(projectRoot, rel), 'utf8'); } catch (error) { if (error.code === 'ENOENT') return null; process.stderr.write(`cannot read ${rel}: ${error.message}\n`); process.exit(2); } };
const norm = (s) => s.replace(/[^a-z0-9]/gi, '').toLowerCase();
const add = (file, line, message) => findings.push({ file, line, message, severity: 'high' });

const schemaFiles = files.filter((f) => SCHEMA.test(f));
// Part (b): a schema change ships with an example and a test.
if (schemaFiles.length) {
  const hasExample = files.some((f) => f.startsWith('packages/contract/examples/'));
  const hasTest = files.some((f) => f.startsWith('packages/contract/test/'));
  for (const f of schemaFiles) {
    if (!hasExample) add(f, 1, `(b) ${f} changed without an example under packages/contract/examples/ in the same change. Fix: add or update an example there that uses the changed schema.`);
    if (!hasTest) add(f, 1, `(b) ${f} changed without a test under packages/contract/test/ in the same change. Fix: add or update a test there that exercises the changed schema.`);
  }
}

// Part (a): types.ts is the generator's output.
const typesText = (files.includes(TYPES) || schemaFiles.length) ? read(TYPES) : null;
if (typesText !== null) {
  const lines = typesText.split('\n');
  if (lines[0] !== HEADER) add(TYPES, 1, `(a) ${TYPES} does not start with the generated header. Fix: ${REGEN}.`);
  let dir = [];
  try { dir = readdirSync(join(projectRoot, 'packages/contract/schema')).filter((n) => n.endsWith('.json')); } catch (error) { if (error.code !== 'ENOENT') { const folder = 'packages/contract/schema'; process.stderr.write(`cannot read ${folder}: ${error.message}\n`); process.exit(2); } }
  const schemas = dir.map((n) => {
    const rel = `packages/contract/schema/${n}`;
    try { return JSON.parse(read(rel)); } catch { add(rel, 1, `${rel} is not valid JSON, so this rule cannot read it. Fix: correct the JSON.`); return null; }
  }).filter(Boolean);
  if (schemas.length) {
    const known = new Set();
    const defs = new Map();
    const walk = (n) => {
      if (!n || typeof n !== 'object') return;
      if (Array.isArray(n)) return n.forEach(walk);
      if (typeof n.title === 'string') known.add(norm(n.title));
      // An OpenAPI 3.1 document keeps its named schemas under components.schemas, its $defs.
      const groups = { $defs: n.$defs, definitions: n.definitions, properties: n.properties, schemas: n.components?.schemas };
      for (const [k, group] of Object.entries(groups)) {
        for (const [name, sub] of Object.entries(group ?? {})) {
          known.add(norm(name));
          if (k !== 'properties' && sub && Array.isArray(sub.enum)) defs.set(norm(name), sub.enum);
        }
      }
      for (const [k, v] of Object.entries(n)) if (!['enum', 'const', 'default', 'examples'].includes(k)) walk(v);
    };
    schemas.forEach(walk);
    // The generator is generate-types.ts and the files beside it that it imports (such as contract-parts.ts).
    const gen = read('packages/contract/scripts/generate-types.ts') ?? '';
    const parts = [...gen.matchAll(/from '\.\/([\w-]+)\.js'/g)].map((m) => read(`packages/contract/scripts/${m[1]}.ts`) ?? '');
    const NAMED = /one\('[^']+',\s*'(\w+)'\)|'[\w-]+\.json':\s*'(\w+)'|list\('\w+',\s*'(\w+)'\)|title: '(\w+)'|export (?:const|type|interface) (\w+)/g;
    for (const text of [gen, ...parts]) for (const m of text.matchAll(NAMED)) known.add(norm(m.slice(1).find(Boolean)));
    const chunks = typesText.split(/\n(?=export )/);
    let at = 1;
    for (const chunk of chunks) {
      const line = at;
      at += chunk.split('\n').length;
      const m = /^export (?:declare )?(?:type|interface|const|enum|function|class) (\w+)/.exec(chunk);
      if (!m) continue;
      const name = m[1];
      if (!known.has(norm(name.replace(/\d+$/, '')))) {
        add(TYPES, line, `(a) ${TYPES} exports ${name}, which no schema $defs key, property, title or the generator produces. Fix: ${REGEN}; put hand-written types in another file.`);
        continue;
      }
      const union = /^export type \w+ =\s*((?:\|?\s*'[^']*'\s*)+)$/.exec(chunk.replace(/\n\/\*\*[\s\S]*$/, '').trim());
      const want = defs.get(norm(name));
      if (union && want && !/\d$/.test(name)) {
        const got = [...union[1].matchAll(/'([^']*)'/g)].map((x) => x[1]);
        if (got.join('|') !== want.join('|')) add(TYPES, line, `(a) ${TYPES} type ${name} is ${got.join(' | ')} but the schema enum is ${want.join(' | ')}. Fix: ${REGEN}.`);
      }
    }
    const custom = schemas.map((s) => s.$defs?.custom?.properties?.name?.enum).find(Array.isArray);
    const listed = /export const customEventNames = \[([\s\S]*?)\]/.exec(typesText);
    if (custom && listed) {
      const got = [...listed[1].matchAll(/'([^']*)'/g)].map((x) => x[1]);
      const line = lines.findIndex((l) => l.startsWith('export const customEventNames')) + 1;
      if (got.join('|') !== custom.join('|')) add(TYPES, line, `(a) customEventNames in ${TYPES} differs from the CUSTOM name enum in the events schema. Fix: ${REGEN}.`);
    }
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-097f', kind: 'deterministic', findings }));
