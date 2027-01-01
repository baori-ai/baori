// @paqad-rule-script
// rule_id: RL-fc32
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
const TS_TEST = /\.test\.(ts|tsx|mts|cts)$/;
const GO_TEST = /_test\.go$/;
const FIX_TS = 'Fix: remove it so the test runs in the gate, or delete the test if it no longer applies.';
const FIX_GO = 'Fix: remove the skip so the test runs in the gate, or delete the test if it no longer applies.';
const TS_CHECKS = [
  // test.only(, it.skip(, describe.todo(, suite.only(
  { re: /(?<![\w$.])(test|it|describe|suite)\s*\.\s*(only|skip|todo)\b/g, what: (m) => `${m[1]}.${m[2]}` },
  // t.skip() and t.todo() on a node:test context
  { re: /(?<![\w$.])t\s*\.\s*(skip|todo)\s*\(/g, what: (m) => `t.${m[1]}()` },
  // test('name', { only: true }) and the shorthand { skip }
  {
    re: /(?<![\w$.])(test|it|describe|suite)\s*\(\s*(['"`])(?:\\.|(?!\2)[\s\S])*?\2\s*,\s*\{[^{}]*?\b(only|skip|todo)\b\s*(?::(?!\s*false\b)|(?=\s*[,}]))/g,
    what: (m) => `the { ${m[3]} } option`,
  },
];
// The two tests of the presence helpers run only on their own platform. There { skip } may stand, and only when the
// file sets it once, to false or to a written reason. Their CI jobs fail when one of them cannot run.
const PLATFORM_TESTS = new Set(['test/presence-helper-linux.test.ts', 'test/presence-helper-mac.test.ts']);
const REASONED = /^const skip = [^\n?]+ \? false : '[^'\n]*[A-Za-z][^'\n]*'$/gm;
const platformSkip = (file, text, match) =>
  PLATFORM_TESTS.has(file) && match[3] === 'skip' && /\{\s*skip\s*$/.test(match[0]) && text[match.index + match[0].length] === '}' && [...text.matchAll(REASONED)].length === 1 && (text.match(/\bskip\s*=(?!=)/g) || []).length === 1;
const GO_CHECK = /\b(\w+)\.(Skip|Skipf|SkipNow)\s*\(/g;
const GO_FUNC = /\bfunc\b\s*(?:\([^()]*\)\s*)?\w*\s*\(([^()]*)\)[^{]*\{/g;
const RECORDER = 'suite.T';

const bodyEnd = (text, open) => {
  let depth = 0;
  for (let i = open; i < text.length; i++) {
    if (text[i] === '{') depth++;
    else if (text[i] === '}' && --depth === 0) return i;
  }
  return text.length;
};
const paramType = (params, name) => {
  let type = null;
  let names = [];
  for (const part of params.split(',').map((p) => p.trim()).filter(Boolean)) {
    const [first, ...rest] = part.split(/\s+/);
    names.push(first);
    if (rest.length === 0) continue;
    if (names.includes(name)) type = rest.join(' ');
    names = [];
  }
  return type;
};
const onRecorder = (text, index, name) => {
  let found = null;
  for (const m of text.matchAll(GO_FUNC)) {
    const open = m.index + m[0].length - 1;
    if (open > index) break;
    if (bodyEnd(text, open) < index) continue;
    const type = paramType(m[1], name);
    if (type !== null) found = type;
  }
  return found === RECORDER;
};

const lineAt = (text, index) => text.slice(0, index).split('\n').length;
const inComment = (text, index) => {
  const lineStart = text.lastIndexOf('\n', index - 1) + 1;
  return /(^\s*(\*|\/\*))|\/\//.test(text.slice(lineStart, index));
};

for (const file of files) {
  if (SKIP.some((re) => re.test(file))) continue;
  const isTs = TS_TEST.test(file);
  if (!isTs && !GO_TEST.test(file)) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  const push = (index, message) => findings.push({ file, line: lineAt(text, index), message, severity: 'high' });
  if (isTs) {
    for (const { re, what } of TS_CHECKS) {
      for (const m of text.matchAll(re)) {
        if (!inComment(text, m.index) && !platformSkip(file, text, m)) push(m.index, `Test uses ${what}, which focuses, skips or parks tests. ${FIX_TS}`);
      }
    }
    continue;
  }
  for (const m of text.matchAll(GO_CHECK)) {
    if (inComment(text, m.index) || onRecorder(text, m.index, m[1])) continue;
    push(m.index, `Go test calls ${m[2]}, which skips it. ${FIX_GO}`);
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-fc32', kind: 'deterministic', findings }));
