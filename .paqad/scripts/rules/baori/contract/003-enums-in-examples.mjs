// @paqad-rule-script
// rule_id: RL-6288
// source: docs/instructions/rules/baori/contract.md
// kind: deterministic
// scope: whole-tree
// runtime: node
// false_positive_surface: "Checks only that each enum value and step kind const occurs as a value in an example data file (.json, .jsonl, .yaml, .yml) under packages/contract/examples/, not that it sits in the matching field, and not that a test exercises it."
import { readFileSync, readdirSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SCHEMA_DIR = 'packages/contract/schema';
const EXAMPLES_DIR = 'packages/contract/examples';
const isObj = (n) => n !== null && typeof n === 'object' && !Array.isArray(n);
const missingOrStop = (rel, error, empty) => { if (error.code === 'ENOENT') return empty; process.stderr.write(`cannot read ${rel}: ${error.message}\n`); process.exit(2); };
const read = (rel) => { try { return readFileSync(join(projectRoot, rel), 'utf8'); } catch (error) { return missingOrStop(rel, error, null); } };
const list = (rel) => { try { return readdirSync(join(projectRoot, rel), { withFileTypes: true }); } catch (error) { return missingOrStop(rel, error, []); } };

const relevant = files.some((f) => f.startsWith('packages/contract/'));
const schemaNames = list(SCHEMA_DIR).filter((d) => d.isFile() && d.name.endsWith('.json')).map((d) => d.name);
if (relevant && schemaNames.length) {
  // Every scalar an example holds, as text.
  const seen = new Set();
  const scalars = (n) => {
    if (Array.isArray(n)) return n.forEach(scalars);
    if (isObj(n)) return Object.values(n).forEach(scalars);
    if (n !== null && n !== undefined) seen.add(String(n));
  };
  const walkDir = (rel) => {
    for (const d of list(rel)) {
      if (d.name.startsWith('.') || d.name === 'node_modules') continue;
      const p = `${rel}/${d.name}`;
      if (d.isDirectory()) { walkDir(p); continue; }
      const text = read(p);
      if (text === null) continue;
      if (p.endsWith('.json')) { try { scalars(JSON.parse(text)); } catch { findings.push({ file: p, line: 1, severity: 'high', message: `${p} is not valid JSON, so this rule cannot read it. Fix: correct the JSON.` }); } }
      if (p.endsWith('.jsonl')) text.split('\n').forEach((l, i) => { try { if (l.trim()) scalars(JSON.parse(l)); } catch { findings.push({ file: p, line: i + 1, severity: 'high', message: `${p} line ${i + 1} is not valid JSON, so this rule cannot read it. Fix: correct the JSON.` }); } });
      if (/\.ya?ml$/.test(p)) {
        for (const raw of text.split('\n')) {
          // Values only: drop comments, list dashes and the key of a key: value line.
          let rest = raw.replace(/(^|\s)#.*$/, '').replace(/^\s*(-\s+)*/, '');
          const kv = /^[^'"[{][^:]*:(\s+|$)/.exec(rest);
          if (kv) rest = rest.slice(kv[0].length);
          for (const t of rest.split(/[[\]{},]/)) {
            const v = t.slice(t.lastIndexOf(': ') + 1).trim().replace(/^(['"])(.*)\1$/, '$2');
            if (v) seen.add(v);
          }
        }
      }
    }
  };
  walkDir(EXAMPLES_DIR);

  for (const name of schemaNames) {
    const rel = `${SCHEMA_DIR}/${name}`;
    const text = read(rel);
    if (text === null) continue;
    let doc;
    try { doc = JSON.parse(text); } catch { findings.push({ file: rel, line: 1, severity: 'high', message: `${rel} is not valid JSON, so this rule cannot read it. Fix: correct the JSON.` }); continue; }
    const lines = text.split('\n');
    let from = 0;
    // Line of the first occurrence of the quoted value at or after the previous hit, in document order.
    const lineOf = (v) => {
      const q = JSON.stringify(v);
      for (let i = from; i < lines.length; i++) if (lines[i].includes(q)) { from = i + 1; return i + 1; }
      const j = lines.findIndex((l) => l.includes(q));
      return j + 1 || 1;
    };
    const report = (what, v, ptr) => findings.push({
      file: rel, line: lineOf(v), severity: 'high',
      message: `${what} ${JSON.stringify(v)} at ${name} ${ptr} appears in no example under ${EXAMPLES_DIR}/. Fix: add an example there that uses ${JSON.stringify(v)}, and a test that exercises it.`,
    });
    const walk = (n, ptr) => {
      if (Array.isArray(n)) return n.forEach((x, i) => walk(x, `${ptr}/${i}`));
      if (!isObj(n)) return;
      if (Array.isArray(n.enum)) for (const v of n.enum) if (!seen.has(String(v))) report('Enum value', v, ptr);
      const kind = isObj(n.properties) && isObj(n.properties.kind) ? n.properties.kind.const : undefined;
      if (kind !== undefined && !seen.has(String(kind))) report('Step kind', kind, `${ptr}/properties/kind`);
      for (const [k, v] of Object.entries(n)) if (!['enum', 'const', 'default', 'examples'].includes(k)) walk(v, `${ptr}/${k}`);
    };
    walk(doc, '');
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-6288', kind: 'deterministic', findings }));
