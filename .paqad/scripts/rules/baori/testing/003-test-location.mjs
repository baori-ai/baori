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
  /(^|\/)(node_modules|dist|__fixtures__|\.git|vendor|testdata)\//,
  /^(\.paqad|\.claude|\.codex|\.idea)\//,
  /^(AGENTS|CLAUDE)\.md$/,
  /^docs\/instructions\/rules\/(_shared|coding|content|security)\//,
  /^docs\/instructions\/workflows\//,
];
// <package>/test/<subject>.test.ts, where <package> is packages/<p>, examples/<p> or the repo root.
const TS_HOME = /^(?:(?:packages|examples)\/[^/]+\/)?test\/[^/]+\.test\.ts$/;

const packageOf = (file) => {
  const m = /^((?:packages|examples)\/[^/]+)\//.exec(file);
  return m ? m[1] : '';
};

const hasCodeBeside = (dir) => {
  try {
    return readdirSync(join(projectRoot, dir), { withFileTypes: true })
      .some((e) => e.isFile() && e.name.endsWith('.go') && !e.name.endsWith('_test.go'));
  } catch { return true; }
};

for (const file of files) {
  if (SKIP.some((re) => re.test(file))) continue;
  if (file.endsWith('.test.ts')) {
    if (TS_HOME.test(file)) continue;
    const pkg = packageOf(file);
    const name = file.split('/').pop();
    const home = pkg ? `${pkg}/test/${name}` : `test/${name}`;
    findings.push({
      file, line: 1, severity: 'high',
      message: `TypeScript test ${file} is outside its package's test/ directory. Fix: move it to ${home}.`,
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
