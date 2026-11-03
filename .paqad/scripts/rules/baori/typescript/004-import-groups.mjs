// @paqad-rule-script
// rule_id: RL-7e6e
// source: docs/instructions/rules/baori/typescript.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
import { readFileSync } from 'node:fs';
import { builtinModules, createRequire } from 'node:module';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const TS_FILE = /\.(ts|mts|cts|tsx)$/;
const BUILTINS = new Set(builtinModules);
const GROUPS = ['Node built-in', 'external package', 'Baori package', 'relative'];
const SKIP = new RegExp(
  '(^|/)(node_modules|dist|__fixtures__)/|^(\\.paqad|\\.claude|\\.codex|\\.idea)/' +
    '|^docs/instructions/(rules/(_shared|coding|content|security)|workflows)/',
);

function loadTs(root) {
  for (const base of [join(root, 'package.json'), import.meta.url]) {
    try {
      return createRequire(base)('typescript');
    } catch {}
  }
  return null;
}

const ts = loadTs(projectRoot);

function groupOf(spec) {
  if (spec.startsWith('node:') || BUILTINS.has(spec)) return 0;
  if (spec.startsWith('.') || spec.startsWith('/')) return 3;
  if (spec === 'baori' || spec.startsWith('baori/') || spec.startsWith('@baori/')) return 2;
  return 1;
}

for (const file of ts ? files : []) {
  if (!TS_FILE.test(file) || SKIP.test(file)) continue;
  let text;
  try {
    text = readFileSync(join(projectRoot, file), 'utf8');
  } catch {
    continue;
  }
  const source = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true);
  let highest = 0;
  let highestSpec = '';
  for (const node of source.statements) {
    if (!ts.isImportDeclaration(node) || !ts.isStringLiteral(node.moduleSpecifier)) continue;
    const spec = node.moduleSpecifier.text;
    const group = groupOf(spec);
    if (group >= highest) {
      highest = group;
      highestSpec = spec;
      continue;
    }
    const { line } = source.getLineAndCharacterOfPosition(node.getStart(source));
    findings.push({
      file,
      line: line + 1,
      message: `Import of '${spec}' (${GROUPS[group]}) comes after '${highestSpec}' (${GROUPS[highest]}). Fix: order the imports as Node built-ins, external packages, Baori packages, then relative, and move this one above '${highestSpec}'.`,
      severity: 'high',
    });
    break;
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-7e6e', kind: 'deterministic', findings }));
