// @paqad-rule-script
// rule_id: RL-4301
// source: docs/instructions/rules/baori/security-by-default.md
// kind: deterministic
// scope: changed-files
// runtime: node
// per_file: true
// false_positive_surface: "Reads lines as text. A banned name inside a string on a code line is reported, and sign( or verify( is reported only in a TypeScript file that mentions node:crypto or crypto., so a method of that name in such a file is reported too."
import { readFileSync } from 'node:fs';
import { join } from 'node:path';

const { projectRoot, files } = JSON.parse(readFileSync(0, 'utf8'));
const findings = [];

const GO = /\.go$/;
const TS = /\.(ts|tsx|mts|cts)$/;
const GO_TEST = /_test\.go$/;
const TS_TEST = /\.(test|spec)\.(ts|tsx|mts|cts)$|(^|\/)(test|tests|__tests__)\/|^\.paqad\/scripts\/rules\/.*\/__fixtures__\//;
const SKIP = /(^|\/)(node_modules|dist|vendor)\/|^(\.paqad|\.claude|\.codex|\.idea)\//;
const JOB_HOMES = ['runtime/internal/cryptojob/', 'packages/contract/src/crypto/'];
const VENDOR_FILE = 'packages/contract/crypto/vendor-schemes.json';

// Test helpers that are not _test files. Explicit paths only, never a pattern (chief ruling C6).
const TEST_HELPERS = new Set([
  'runtime/internal/connector/vendortest/resolver.go',
  'runtime/internal/connector/vendortest/sigv4.go',
  'runtime/internal/drivers/drivertest/signer.go',
  'runtime/internal/learning/licence/licencetest/licencetest.go',
  'runtime/internal/channels/slack/fake.go',
  'runtime/internal/channels/teams/fake.go',
  'packages/contract/scripts/chain-kit-parts.ts',
  'packages/contract/scripts/make-c9-kit.ts',
  'packages/contract/scripts/make-signing-kit.ts',
  'packages/contract/scripts/signing-kit-keys.ts',
]);

const SIGN = 'the signing.longLived job (long-lived records) or the signing.request job (requests)';
const SEAL = 'the sealing job';
const MAC = 'the mac job (message stamps) or the keyedDigest job (hidden name tags)';
const KDF = 'the kdf job';
const DIGEST = 'the digest job (SHA-256)';

const GO_BANNED = {
  'crypto/ecdsa': SIGN,
  'crypto/ed25519': SIGN,
  'crypto/rsa': SIGN,
  'crypto/mldsa': SIGN,
  'crypto/aes': SEAL,
  'crypto/cipher': SEAL,
  'crypto/hmac': MAC,
  'crypto/hkdf': KDF,
  'crypto/md5': DIGEST,
  'crypto/sha1': DIGEST,
};

const TS_BANNED = [
  [/\bcreateSign\b/, 'createSign', SIGN],
  [/\bcreateVerify\b/, 'createVerify', SIGN],
  [/\bcreateCipheriv\b/, 'createCipheriv', SEAL],
  [/\bcreateDecipheriv\b/, 'createDecipheriv', SEAL],
  [/\bcreateHmac\b/, 'createHmac', MAC],
  [/\bgenerateKeyPair\w*/, 'generateKeyPair', SIGN],
  [/\bhkdf(Sync)?\b/, 'hkdf', KDF],
  [/\bsubtle\./, 'subtle', 'the matching job from crypto-suite.json'],
];
const TS_BARE = [
  [/(?<![\w$])sign\(|\.sign\(/, 'sign(', SIGN],
  [/(?<![\w$])verify\(|\.verify\(/, 'verify(', SIGN],
];
const MENTIONS_CRYPTO = /node:crypto|from ['"]crypto['"]|\bcrypto\./;

const vendorFiles = new Set();
try {
  const list = JSON.parse(readFileSync(join(projectRoot, VENDOR_FILE), 'utf8'));
  for (const entry of Array.isArray(list) ? list : []) {
    for (const file of entry.files ?? []) vendorFiles.add(file);
  }
} catch (error) {
  if (error.code !== 'ENOENT') {
    process.stderr.write(`cannot read ${VENDOR_FILE}: ${error.message}\n`);
    process.exit(2);
  }
}

const report = (file, line, name, job) => {
  findings.push({
    file,
    line,
    severity: 'high',
    message: `${file} uses ${name} directly. Ask for ${job} through the crypto job seam (runtime/internal/cryptojob or @baori/contract/crypto) instead. A protocol a vendor fixes may be listed with a reason in ${VENDOR_FILE}, and a test helper in TEST_HELPERS of 005-crypto-through-jobs.mjs.`,
  });
};

for (const file of files) {
  const isGo = GO.test(file);
  if (!isGo && !TS.test(file)) continue;
  if (SKIP.test(file)) continue;
  if (isGo ? GO_TEST.test(file) : TS_TEST.test(file)) continue;
  if (JOB_HOMES.some((home) => file.startsWith(home))) continue;
  if (vendorFiles.has(file) || TEST_HELPERS.has(file)) continue;
  let text;
  try {
    text = readFileSync(join(projectRoot, file), 'utf8');
  } catch (error) {
    if (error.code === 'ENOENT') continue;
    process.stderr.write(`cannot read ${file}: ${error.message}\n`);
    process.exit(2);
  }
  const lines = text.split('\n');
  if (isGo) {
    const head = lines.slice(0, 20).join('\n');
    if (/^\/\/go:build\s+swapdrill\s*$/m.test(head)) continue;
    lines.forEach((line, i) => {
      const found = /^\s*(?:import\s+)?(?:[\w.]+\s+)?"(crypto\/[a-z0-9]+)"/.exec(line);
      if (found && GO_BANNED[found[1]]) report(file, i + 1, `"${found[1]}"`, GO_BANNED[found[1]]);
    });
    continue;
  }
  const bare = MENTIONS_CRYPTO.test(text);
  lines.forEach((line, i) => {
    const code = line.trim();
    if (code.startsWith('//') || code.startsWith('*') || code.startsWith('/*')) return;
    for (const [pattern, name, job] of [...TS_BANNED, ...(bare ? TS_BARE : [])]) {
      if (pattern.test(line)) report(file, i + 1, name, job);
    }
  });
}
process.stdout.write(JSON.stringify({ rule_id: 'RL-4301', kind: 'deterministic', findings }));
