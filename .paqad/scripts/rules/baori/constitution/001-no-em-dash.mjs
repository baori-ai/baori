// @paqad-rule-script
// rule_id: RL-3a5b
// source: docs/instructions/rules/baori/constitution.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];
const RE = /\u2014/;
const SKIP_FILE = /(^|\/)(node_modules|dist|\.git)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\//;
const PAQAD_OWNED = /^(\.paqad\/(?!scripts\/rules\/(?:baori|react)\/)|\.claude\/|\.codex\/|\.idea\/|(AGENTS|CLAUDE)\.md$|docs\/instructions\/rules\/(_shared|coding|content|security)\/|docs\/instructions\/rules\/(rule-script-map|module-map)\.yml$|docs\/instructions\/workflows\/)/;
const BINARY = /\.(png|jpg|jpeg|gif|webp|ico|pdf|woff2?|ttf|zip|gz|tgz)$/i;
// A recorded Sigstore bundle holds Rekor's signed checkpoint note, whose format puts an em dash inside the signed bytes;
// changing it breaks the signature, so these files alone are left out.
const SIGNED_BYTES = /^runtime\/internal\/dsse\/keyless\/testdata\/[^/]+\.sigstore\.json$/;
const MSG = 'Em dash found. Use a comma, a colon, parentheses or a new sentence.';
for (const file of files) {
  if (SKIP_FILE.test(file) || BINARY.test(file) || PAQAD_OWNED.test(file) || SIGNED_BYTES.test(file)) continue;
  let text;
  try { text = readFileSync(join(projectRoot, file), 'utf8'); } catch (error) { if (error.code === 'ENOENT') continue; process.stderr.write(`cannot read ${file}: ${error.message}\n`); process.exit(2); }
  text.split('\n').forEach((line, i) => {
    if (RE.test(line)) findings.push({ file, line: i + 1, message: MSG, severity: 'high' });
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-3a5b', kind: 'deterministic', findings }));
