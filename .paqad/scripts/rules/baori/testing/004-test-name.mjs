// @paqad-rule-script
// rule_id: RL-1095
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
// test(, it(, describe(, suite( and a node:test subtest t.test(, with an optional .only/.skip/.todo.
const TS_CALL = /(?<![\w$.])(t\.test|test|it|describe|suite)(?:\s*\.\s*(?:only|skip|todo))?\s*\(\s*(['"`])/g;
const GO_CALL = /\b\w+\.Run\(\s*(["`])/g;
// The word itself, not an identifier that begins with it ("test:tap runs ..." names a script).
const BAD = /^\s*(should|test(?:s|ing|ed)?)(?=$|\s|n't|[:,.;!-](?:\s|$))/i;

const readName = (text, start, quote) => {
  let out = '';
  for (let i = start; i < text.length && out.length < 80; i += 1) {
    const ch = text[i];
    if (ch === '\\' && quote !== '`') { out += text[i + 1] ?? ''; i += 1; continue; }
    if (ch === quote || (quote === '`' && ch === '$' && text[i + 1] === '{')) break;
    if (ch === '\n' && quote !== '`') break;
    out += ch;
  }
  return out;
};

const lineAt = (text, index) => text.slice(0, index).split('\n').length;
const inComment = (text, index) => {
  const lineStart = text.lastIndexOf('\n', index - 1) + 1;
  return /^\s*(\/\/|\*|\/\*)/.test(text.slice(lineStart, index));
};

for (const file of files) {
  if (SKIP.some((re) => re.test(file))) continue;
  const isTs = TS_TEST.test(file);
  if (!isTs && !GO_TEST.test(file)) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  const re = isTs ? TS_CALL : GO_CALL;
  re.lastIndex = 0;
  for (const m of text.matchAll(re)) {
    if (inComment(text, m.index)) continue;
    const quote = isTs ? m[2] : m[1];
    const name = readName(text, m.index + m[0].length, quote);
    const bad = BAD.exec(name);
    if (!bad) continue;
    const what = isTs ? `${m[1]}()` : 't.Run';
    findings.push({
      file, line: lineAt(text, m.index), severity: 'high',
      message: `The ${what} name "${name.trim()}" starts with "${bad[1]}". Fix: rename it to a sentence about the behaviour, such as "refuses a write without access".`,
    });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-1095', kind: 'deterministic', findings }));
