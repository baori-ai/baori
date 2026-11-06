// @paqad-rule-script
// rule_id: RL-cdbf
// source: docs/instructions/rules/baori/security-by-default.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "A long random value assigned to a key/token/secret/password name that is not a secret; mark fakes with fake, dummy or example."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const SKIP_FILE = /(^|\/)(node_modules|dist|\.git)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\/|(^|\/)(package-lock\.json|npm-shrinkwrap\.json|go\.sum)$/;
const OWNED = /^(\.paqad|\.claude|\.codex|\.idea)\/|^(AGENTS|CLAUDE)\.md$|^docs\/instructions\/rules\/(_shared|coding|content|security)\/|^docs\/instructions\/rules\/(rule-script-map|module-map)\.yml$|^docs\/instructions\/workflows\//;
const BINARY = /\.(png|jpg|jpeg|gif|webp|ico|pdf|woff2?|ttf|zip|gz|tgz|wasm)$/i;
const FAKE = /fake|dummy|example|placeholder|redacted|x{6,}/i;

// Each detector returns the matched value so the fake check can see it; the value is never printed.
const SHAPES = [
  ['an OpenAI or Anthropic style key (sk-)', /(?<![A-Za-z0-9_-])sk-(?:ant-|proj-)?(?=[A-Za-z0-9_-]*\d)[A-Za-z0-9_-]{20,}/g],
  ['a GitHub token', /(?<![A-Za-z0-9_])(?:gh[opsur]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})/g],
  ['a Slack token', /(?<![A-Za-z0-9_-])(?:xox[bpas]|xapp)-[A-Za-z0-9-]{10,}/g],
  ['an AWS access key id', /(?<![A-Za-z0-9])AKIA[0-9A-Z]{16}(?![A-Za-z0-9])/g],
  ['a JWT', /eyJ[A-Za-z0-9_-]{8,}\.eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}/g],
  ['a PEM private key block', /-----BEGIN (?:[A-Z]+ )*PRIVATE KEY-----/g],
];
// A long hex or base64 value assigned to a name that says key, token, secret or password.
const ASSIGN = /([A-Za-z0-9_.-]*(?:key|token|secret|passw(?:or)?d)[A-Za-z0-9_.-]*)["'`]?\s*[:=]\s*["'`]?([A-Za-z0-9+/_=-]{32,})/gi;
const DIGEST_NAME = /hash|digest|integrity|checksum|sha\d*/i;

function longSecret(name, value) {
  if (DIGEST_NAME.test(name)) return false;
  if (/^[0-9a-f]{32,}$/i.test(value)) return true;
  const b64 = value.replace(/=+$/, '');
  return b64.length >= 40 && /^[A-Za-z0-9+/_-]+$/.test(b64) && /\d/.test(b64) && /[a-z]/.test(b64) && /[A-Z]/.test(b64);
}

for (const file of files) {
  if (SKIP_FILE.test(file) || OWNED.test(file) || BINARY.test(file)) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  if (text.includes('\u0000')) continue;
  text.split('\n').forEach((line, i) => {
    const kinds = new Set();
    for (const [kind, re] of SHAPES) {
      for (const m of line.matchAll(re)) if (!FAKE.test(m[0])) kinds.add(kind);
    }
    if (kinds.size === 0) for (const m of line.matchAll(ASSIGN)) {
      if (!FAKE.test(m[2]) && longSecret(m[1], m[2])) kinds.add(`a long secret value assigned to '${m[1]}'`);
    }
    for (const kind of kinds) {
      findings.push({
        file,
        line: i + 1,
        message: `Line holds what looks like ${kind}. Fix: remove it, rotate the key if it was real, and read it from the guard's secrets or the environment; tests use a value such as 'fake-key'.`,
        severity: 'critical',
      });
    }
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-cdbf', kind: 'deterministic', findings }));
