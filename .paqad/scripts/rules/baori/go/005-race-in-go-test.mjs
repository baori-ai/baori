// @paqad-rule-script
// rule_id: RL-f26f
// source: docs/instructions/rules/baori/go.md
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
const GO_TEST = /(^|\s)go\s+test(\s|$)/;
const RACE = /(^|\s)--?race(=true)?(\s|$)/;

for (const file of files) {
  if (SKIP.some((re) => re.test(file)) || !/(^|\/)package\.json$/.test(file)) continue;
  let text;
  let manifest;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  try { manifest = JSON.parse(text); } catch { findings.push({ file, line: 1, severity: 'high', message: `${file} is not valid JSON, so this rule cannot read it. Fix: correct the JSON.` }); continue; }
  const lines = text.split('\n');
  for (const [name, command] of Object.entries(manifest?.scripts ?? {})) {
    if (typeof command !== 'string') continue;
    const missing = command.split(/&&|\|\||;|\|/).some((part) => GO_TEST.test(part) && !RACE.test(part));
    if (!missing) continue;
    const idx = lines.findIndex((l) => l.includes(`"${name}"`) && l.includes('go test'));
    findings.push({
      file, line: idx >= 0 ? idx + 1 : 1, severity: 'high',
      message: `Script ${name} runs go test without -race. Fix: run it as go test -race ./... so the gate catches data races.`,
    });
  }
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-f26f', kind: 'deterministic', findings }));
