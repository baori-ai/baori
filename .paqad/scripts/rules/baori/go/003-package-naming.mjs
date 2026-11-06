// @paqad-rule-script
// rule_id: RL-c408
// source: docs/instructions/rules/baori/go.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "An exported Get<Name> method required by an outside interface the package must satisfy."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SKIP = [
  /(^|\/)(node_modules|dist|\.git|vendor|testdata)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\//,
  /^(\.paqad|\.claude|\.codex|\.idea)\//,
  /^(AGENTS|CLAUDE)\.md$/,
  /^docs\/instructions\/rules\/(_shared|coding|content|security)\//,
  /^docs\/instructions\/workflows\//,
];
const VAGUE = new Set(['util', 'utils', 'common', 'helpers', 'helper', 'shared', 'lib', 'misc', 'base']);
const GENERATED = /^\/\/ Code generated .* DO NOT EDIT\.$/m;
const PACKAGE = /^package\s+(\w+)/m;
const GETTER = /^func\s+(?:\([^)]*\)\s*)?(Get([A-Z]\w*))\s*[[(]/;

const push = (file, line, message) => findings.push({ file, line, message, severity: 'high' });

for (const file of files) {
  if (SKIP.some((re) => re.test(file)) || !file.endsWith('.go') || file.endsWith('_test.go')) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  if (GENERATED.test(text)) continue;
  const lines = text.split('\n');

  const pkg = PACKAGE.exec(text);
  if (!pkg || pkg[1] === 'main' || pkg[1].endsWith('_test')) continue;
  const name = pkg[1];
  const pkgLine = lines.findIndex((l) => /^package\s/.test(l)) + 1;
  if (!/^[a-z][a-z0-9]*$/.test(name)) {
    push(file, pkgLine, `Package name ${name} is not short lowercase. Fix: rename it to one lowercase word with no underscores or capitals.`);
  } else if (VAGUE.has(name)) {
    push(file, pkgLine, `Package name ${name} says nothing about what it holds. Fix: rename it after what it provides, and move each piece into the package that uses it.`);
  }

  lines.forEach((raw, i) => {
    const m = GETTER.exec(raw);
    if (!m) return;
    push(file, i + 1, `Exported ${m[1]} has a Get prefix. Fix: rename it to ${m[2]}.`);
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-c408', kind: 'deterministic', findings }));
