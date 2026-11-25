import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { verifyEnvelope, type PayloadType, type SignatureScheme } from '@baori/contract/signing'

import { GO_PROOF_LIMIT_MS, goProof } from './go-proofs/runner.js'

const root = fileURLToPath(new URL('..', import.meta.url))
const kitDir = join(root, 'packages/contract/conformance/signing')
const scratch = mkdtempSync(join(tmpdir(), 'baori-go-signed-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

interface KitKey {
  readonly keyid: string
  readonly scheme: SignatureScheme
  readonly public_key: string
}

interface GoSigned {
  readonly name: string
  readonly payload_type: PayloadType
  readonly input: string
  readonly keys: readonly KitKey[]
  readonly code: string
}

/** Runs the Go test that signs the envelopes and writes them, with Go's own verdict for each, to a file. */
const goSigned = (): Promise<GoSigned[]> => {
  const out = join(scratch, 'go-signed.json')
  return new Promise((resolve, reject) => {
    execFile(
      'go',
      ['test', './internal/dsse/', '-run', '^TestGoSignsForTypeScript$', '-count=1'],
      {
        cwd: join(root, 'runtime'),
        env: { ...process.env, DSSE_GO_SIGNED_OUT: out },
        timeout: GO_PROOF_LIMIT_MS,
      },
      (error, stdout, stderr) => {
        if (error !== null) {
          reject(new Error(`${error.message}\n${stdout}${stderr}`))
          return
        }
        resolve(JSON.parse(readFileSync(out, 'utf8')) as GoSigned[])
      },
    )
  })
}

// @obligation AC-33
void test('AC-33: Go and TS agree', { timeout: GO_PROOF_LIMIT_MS }, async () => {
  const cases = await goSigned()
  assert.ok(cases.length >= 8, `Go signed only ${String(cases.length)} envelopes`)
  for (const one of cases) {
    const verified = await verifyEnvelope(one.input, {
      payloadType: one.payload_type,
      keys: one.keys.map((key) => ({
        keyid: key.keyid,
        scheme: key.scheme,
        publicKeyPem: key.public_key,
      })),
    })
    const code = verified.ok ? '' : verified.refusal.code
    assert.equal(code, one.code, `${one.name}: TypeScript gives "${code}", Go gives "${one.code}"`)
  }
  assert.deepEqual(
    new Set(cases.filter((one) => one.code === '').map((one) => one.keys[0]?.scheme)),
    new Set(['ecdsa-p256-sha256', 'rsa-pkcs1v15-sha256', 'rsa-pss-sha256']),
    'Go signs under every scheme',
  )
})

// @obligation AC-33
void test(
  'AC-33: Go verifies every envelope of the TypeScript signing kit with the same verdict',
  goProof(
    'internal/dsse/TestTSKitVerifiesInGo',
    'internal/dsse/keyless/TestTSKitKeylessCasesVerifyInGo',
  ),
)

interface KitIndex {
  readonly cases: readonly {
    readonly name: string
    readonly code: string | null
    readonly verdict: string
  }[]
}

// @obligation AC-32
void test('AC-32: every refusal code is covered', () => {
  const common = JSON.parse(
    readFileSync(join(root, 'packages/contract/schema/common.json'), 'utf8'),
  ) as { $defs: { signatureRefusal: { enum: string[] } } }
  const { cases } = JSON.parse(readFileSync(join(kitDir, 'index.json'), 'utf8')) as KitIndex
  const covered = new Set(cases.map((one) => one.code ?? ''))
  for (const code of common.$defs.signatureRefusal.enum) {
    assert.ok(covered.has(code), `refusal code ${code} has no case in the signing kit; add one`)
  }
  for (const one of cases) {
    assert.equal(one.verdict === 'refuse', (one.code ?? '') !== '', `kit case ${one.name}`)
  }
})

// @obligation AC-32
void test(
  'AC-32: Go fails when a refusal code has no kit case',
  goProof('internal/dsse/TestEveryCodeHasAKitCase'),
)
