// @paqad-rule-script
// rule_id: RL-8fca
// source: docs/instructions/rules/baori/testing.md
// kind: deterministic
// scope: changed-files
// runtime: node
// false_positive_surface: "A Go package made only of external tests, which has no non-test .go file beside them."
import { readFileSync, readdirSync } from 'node:fs';
import { dirname, join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SKIP = [
  /(^|\/)(node_modules|dist|\.git|vendor|testdata)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\//,
  /^(\.paqad|\.claude|\.codex|\.idea)\//,
  /^(AGENTS|CLAUDE)\.md$/,
  /^packages\/baori\/test\/__fixtures__\/worker-shop\/app\/fakes\/ignored\.test\.ts$/,
  /^docs\/instructions\/rules\/(_shared|coding|content|security)\//,
  /^docs\/instructions\/workflows\//,
];
const FRAMEWORK_HOME = /^(?:packages\/[^/]+\/)?test\/[^/]+\.test\.ts$/;
const APP_HOME = /^examples\/[^/]+\/agents\/tests\/(?:[^/]+\/)?[^/]+\.test\.ts$/;

const homeOf = (file) => {
  const name = file.split('/').pop();
  const app = /^(examples\/[^/]+)\//.exec(file);
  if (app) return { where: 'an application keeps its tests in tests/ or tests/<module>/', to: app[1] + '/agents/tests/' + name };
  const pkg = /^(packages\/[^/]+)\//.exec(file);
  return { where: "framework code keeps its tests in test/", to: (pkg ? pkg[1] + '/' : '') + 'test/' + name };
};

const hasCodeBeside = (dir) => {
  try {
    return readdirSync(join(projectRoot, dir), { withFileTypes: true })
      .some((e) => e.isFile() && e.name.endsWith('.go') && !e.name.endsWith('_test.go'));
  } catch (error) { if (error.code === 'ENOENT') return true; process.stderr.write(`cannot read ${dir}: ${error.message}\n`); process.exit(2); }
};

for (const file of files) {
  if (SKIP.some((re) => re.test(file))) continue;
  if (file.endsWith('.test.ts')) {
    if (FRAMEWORK_HOME.test(file) || APP_HOME.test(file)) continue;
    const home = homeOf(file);
    findings.push({
      file, line: 1, severity: 'high',
      message: `TypeScript test ${file} is outside its home: ${home.where}. Fix: move it to ${home.to}.`,
    });
    continue;
  }
  if (file.endsWith('_test.go')) {
    const dir = dirname(file);
    if (hasCodeBeside(dir)) continue;
    findings.push({
      file, line: 1, severity: 'high',
      message: `Go test ${file} has no non-test .go file beside it. Fix: move it into the directory of the code it tests, named <file>_test.go after that file.`,
    });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-8fca', kind: 'deterministic', findings }));
