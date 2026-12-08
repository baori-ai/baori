// @obligation AC-12, AC-14, AC-15
import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { readdirSync } from 'node:fs'
import { join, relative } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

const root = fileURLToPath(new URL('..', import.meta.url))
const SCRIPT = '.paqad/scripts/rules/baori/security-by-default/005-crypto-through-jobs'

interface Finding {
  readonly file: string
  readonly line: number
  readonly message: string
}

const filesIn = (folder: string): string[] =>
  readdirSync(folder, { recursive: true, withFileTypes: true })
    .filter((entry) => entry.isFile())
    .map((entry) => relative(folder, join(entry.parentPath, entry.name)))
    .sort()

function judge(side: 'pass' | 'fail', only?: string[]): Finding[] {
  const projectRoot = join(root, SCRIPT, '__fixtures__', side)
  const input = JSON.stringify({ projectRoot, files: only ?? filesIn(projectRoot) })
  const out = execFileSync(process.execPath, [join(root, `${SCRIPT}.mjs`)], { input })
  return (JSON.parse(out.toString()) as { findings: Finding[] }).findings
}

const GO_IMPORTS = [
  'ecdsa',
  'ed25519',
  'rsa',
  'aes',
  'cipher',
  'hmac',
  'hkdf',
  'mldsa',
  'md5',
  'sha1',
]
const NODE_CALLS: readonly (readonly [string, string])[] = [
  ['create-sign', 'createSign'],
  ['create-verify', 'createVerify'],
  ['sign', 'sign('],
  ['verify', 'verify('],
  ['create-cipheriv', 'createCipheriv'],
  ['create-decipheriv', 'createDecipheriv'],
  ['create-hmac', 'createHmac'],
  ['generate-key-pair', 'generateKeyPair'],
  ['generate-key-pair-sync', 'generateKeyPair'],
  ['hkdf', 'hkdf'],
  ['subtle', 'subtle'],
]

void test('AC-12: every fail fixture is flagged by name, and no pass fixture is', () => {
  assert.deepEqual(judge('pass'), [])
  const failed = judge('fail')
  for (const name of GO_IMPORTS) {
    const file = `runtime/internal/bad/${name}.go`
    const found = failed.filter((finding) => finding.file === file)
    assert.equal(found.length, 1, file)
    assert.ok(
      found.some((finding) => finding.message.includes(`"crypto/${name}"`)),
      file,
    )
  }
  for (const [name, call] of NODE_CALLS) {
    const file = `packages/bad/src/${name}.ts`
    const found = failed.filter((finding) => finding.file === file)
    assert.ok(found.length > 0, file)
    assert.ok(
      found.some((finding) => finding.message.includes(`uses ${call} directly`)),
      file,
    )
  }
})

void test('AC-12: a _test file, a test folder, a comment and the swapdrill build tag are not flagged', () => {
  const passed = [
    'runtime/internal/other/ecdsa_test.go',
    'packages/app/test/helper.ts',
    'packages/app/src/digest.ts',
    'runtime/internal/swapdrill/driver.go',
  ]
  assert.deepEqual(judge('pass', passed), [])
  assert.equal(judge('fail', ['runtime/internal/swapdrill/driver.go']).length, 1)
})

void test('AC-12: the job homes and each explicit test-helper path are allowed, and a near-miss path is not', () => {
  const allowed = [
    'runtime/internal/cryptojob/drivers/ecdsap256.go',
    'packages/contract/src/crypto/drivers/ecdsa-p256.ts',
    'runtime/internal/connector/vendortest/resolver.go',
    'packages/contract/scripts/make-signing-kit.ts',
  ]
  assert.deepEqual(judge('pass', allowed), [])
  const near = judge('fail', ['runtime/internal/connector/vendortest/other.go'])
  assert.equal(near.length, 1)
})

void test('AC-14: a file listed in vendor-schemes.json is allowed and the same code in an unlisted file fails', () => {
  assert.deepEqual(judge('pass', ['runtime/internal/signing/stripe.go']), [])
  const unlisted = judge('fail', ['runtime/internal/signing/unlisted.go'])
  assert.equal(unlisted.length, 1)
  assert.ok(unlisted.every((finding) => finding.message.includes('vendor-schemes.json')))
})

const messageOf = (file: string): string =>
  judge('fail', [file])
    .map((finding) => `${finding.file}:${String(finding.line)} ${finding.message}`)
    .join('\n')

void test('AC-15: a failure names the file, the line and the job to use instead', () => {
  assert.match(
    messageOf('runtime/internal/bad/hmac.go'),
    /^runtime\/internal\/bad\/hmac\.go:3 runtime\/internal\/bad\/hmac\.go uses "crypto\/hmac" directly\. Ask for the mac job .* instead/,
  )
  assert.match(messageOf('runtime/internal/bad/ecdsa.go'), /signing\.longLived job/)
  assert.match(messageOf('runtime/internal/bad/aes.go'), /sealing job/)
})
