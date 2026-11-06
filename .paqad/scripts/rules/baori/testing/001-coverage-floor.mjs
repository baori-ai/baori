// @paqad-rule-script
// rule_id: RL-0b2d
// source: docs/instructions/rules/baori/testing.md
// kind: deterministic
// scope: changed-files
// runtime: node
// false_positive_surface: "A package under packages/ with a src/ directory whose coverage is enforced by a runner other than its own test script."
import { existsSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SKIP = [
  /(^|\/)(node_modules|dist|\.git)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\//,
  /^(\.paqad|\.claude|\.codex|\.idea)\//,
  /^(AGENTS|CLAUDE)\.md$/,
  /^docs\/instructions\/rules\/(_shared|coding|content|security)\//,
  /^docs\/instructions\/workflows\//,
];
const PKG_FILE = /^packages\/([^/]+)\/(package\.json$|src\/)/;
const FLOOR = 95;
const KINDS = ['lines', 'branches', 'functions'];
const FULL =
  '--experimental-test-coverage --test-coverage-lines=95 --test-coverage-branches=95 --test-coverage-functions=95';

const isDir = (p) => {
  try { return statSync(p).isDirectory(); } catch (error) { if (error.code === 'ENOENT') return false; process.stderr.write(`cannot read ${p}: ${error.message}\n`); process.exit(2); }
};

const packages = new Set();
for (const file of files) {
  if (SKIP.some((re) => re.test(file))) continue;
  const m = PKG_FILE.exec(file);
  if (m) packages.add(m[1]);
}

for (const name of packages) {
  const dir = join(projectRoot, 'packages', name);
  const manifestPath = join(dir, 'package.json');
  if (!isDir(join(dir, 'src')) || !existsSync(manifestPath)) continue;
  let text;
  let manifest;
  const file = `packages/${name}/package.json`;
  try { text = readFileSync(manifestPath, 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  try { manifest = JSON.parse(text); } catch { findings.push({ file, line: 1, severity: 'high', message: `${file} is not valid JSON, so this rule cannot read it. Fix: correct the JSON.` }); continue; }
  const lines = text.split('\n');
  const testIdx = lines.findIndex((l) => /^\s*"test"\s*:/.test(l));
  const line = testIdx >= 0 ? testIdx + 1 : 1;
  const script = manifest?.scripts?.test;
  if (typeof script !== 'string') {
    findings.push({
      file, line, severity: 'high',
      message: `packages/${name} has a src/ directory but no test script. Fix: add a "test" script that runs node --test with ${FULL}.`,
    });
    continue;
  }
  const problems = [];
  if (!/(^|\s)--experimental-test-coverage(\s|$)/.test(script)) problems.push('--experimental-test-coverage is missing');
  for (const kind of KINDS) {
    const m = new RegExp(`--test-coverage-${kind}=(\\d+(?:\\.\\d+)?)`).exec(script);
    if (!m) problems.push(`--test-coverage-${kind} is missing`);
    else if (Number(m[1]) < FLOOR) problems.push(`--test-coverage-${kind} is ${m[1]}, below ${FLOOR}`);
  }
  if (problems.length > 0) {
    findings.push({
      file, line, severity: 'high',
      message: `The test script of packages/${name} does not enforce the 95% coverage floor (${problems.join('; ')}). Fix: make the test script carry ${FULL}.`,
    });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-0b2d', kind: 'deterministic', findings }));
