// @paqad-rule-script
// rule_id: RL-eff2
// source: docs/instructions/rules/baori/testing.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SKIP = [
  /(^|\/)(node_modules|dist|\.git|vendor)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\//,
  /^(\.paqad|\.claude|\.codex|\.idea)\//,
  /^(AGENTS|CLAUDE)\.md$/,
  /^docs\/instructions\/rules\/(_shared|coding|content|security)\//,
  /^docs\/instructions\/workflows\//,
];
const NPM_NAMES = new Set(['vitest', 'jest', 'mocha', 'ava', 'tap', 'uvu', 'chai', 'sinon', 'testdouble', 'jasmine', 'expect']);
const npmBanned = (name) =>
  NPM_NAMES.has(name) || /^@(jest|vitest)\//.test(name) || NPM_NAMES.has(name.replace(/^@types\//, ''));
const DEP_FIELDS = ['dependencies', 'devDependencies', 'peerDependencies', 'optionalDependencies'];
const GO_BANNED = /^(github\.com\/stretchr\/testify|github\.com\/golang\/mock|go\.uber\.org\/mock|github\.com\/onsi\/gomega|github\.com\/onsi\/ginkgo)(\/|$)/;
const NPM_FIX = 'Fix: remove it and write the test with node:test and node:assert/strict (use mock from node:test for fakes).';
const GO_FIX = 'Fix: remove it and write the test with the standard testing package and plain if checks.';

const push = (file, line, message) => findings.push({ file, line, message, severity: 'high' });

for (const file of files) {
  if (SKIP.some((re) => re.test(file))) continue;
  const isManifest = /(^|\/)package\.json$/.test(file);
  const isGoMod = /(^|\/)go\.mod$/.test(file);
  const isGo = /\.go$/.test(file);
  if (!isManifest && !isGoMod && !isGo) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  const lines = text.split('\n');

  if (isManifest) {
    let manifest;
    try { manifest = JSON.parse(text); } catch { findings.push({ file, line: 1, severity: 'high', message: `${file} is not valid JSON, so this rule cannot read it. Fix: correct the JSON.` }); continue; }
    for (const field of DEP_FIELDS) {
      for (const name of Object.keys(manifest?.[field] ?? {})) {
        if (!npmBanned(name)) continue;
        const idx = lines.findIndex((l) => l.includes(`"${name}"`));
        push(file, idx >= 0 ? idx + 1 : 1, `Third-party test library ${name} in ${field}. ${NPM_FIX}`);
      }
    }
    continue;
  }

  if (isGoMod) {
    let inRequire = false;
    lines.forEach((raw, i) => {
      const line = raw.replace(/\/\/.*$/, '').trim();
      if (/^require\s*\($/.test(line)) { inRequire = true; return; }
      if (inRequire && line === ')') { inRequire = false; return; }
      const mod = inRequire ? line.split(/\s+/)[0] : /^require\s+(\S+)/.exec(line)?.[1];
      if (mod && GO_BANNED.test(mod)) push(file, i + 1, `Third-party Go test module ${mod} in go.mod. ${GO_FIX}`);
    });
    continue;
  }

  let inImport = false;
  lines.forEach((raw, i) => {
    const line = raw.replace(/\/\/.*$/, '').trim();
    if (/^import\s*\($/.test(line)) { inImport = true; return; }
    if (inImport && line === ')') { inImport = false; return; }
    const m = inImport
      ? /^(?:[\w.]+\s+)?"([^"]+)"$/.exec(line)
      : /^import\s+(?:[\w.]+\s+)?"([^"]+)"$/.exec(line);
    if (m && GO_BANNED.test(m[1])) push(file, i + 1, `Third-party Go test package ${m[1]} imported. ${GO_FIX}`);
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-eff2', kind: 'deterministic', findings }));
