import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { createPublicKey } from 'node:crypto'
import { mkdtempSync, readFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import {
  checkApprovalStatement,
  checkRelease,
  checkTrustPolicy,
  policyRuleCodes,
  readTrustPolicy,
  type Checked,
} from '../src/index.js'
import { envelopeOfBundle, verifyEnvelope, type PayloadType } from '../src/signing/index.js'

type Json = Record<string, unknown>
const root = fileURLToPath(new URL('..', import.meta.url))
const read = (path: string): string => readFileSync(join(root, path), 'utf8')

const regenerated = (script: string): string => {
  const out = join(mkdtempSync(join(tmpdir(), 'kit-')), 'kit.json')
  execFileSync(process.execPath, ['--import', 'tsx', script, out], {
    cwd: root,
    env: { ...process.env, NODE_OPTIONS: '' },
  })
  return readFileSync(out, 'utf8')
}

interface ChainCase {
  name: string
  kind: 'policy' | 'break-glass' | 'release' | 'approval'
  now: string
  current: Json
  bundle: string
  verdict: 'accept' | 'refuse'
  code?: string
}
const chain = JSON.parse(read('conformance/c10-chain/cases.json')) as {
  payload_types: Record<'policy' | 'release' | 'approval', PayloadType>
  cases: ChainCase[]
}

const chainCodes = [
  'policy-signer-outside',
  'policy-signatures-short',
  'policy-sequence-skipped',
  'policy-previous-mismatch',
  'policy-expiry-too-long',
  'policy-key-removed',
  'policy-widening-one-signature',
  'policy-strict-without-presence',
  'policy-presence-keys-short',
  'policy-ci-name-only',
  'policy-ci-not-staging',
  'policy-test-key-change',
  'policy-remove-needs-two',
  'policy-webmail-domain',
  'policy-person-unbound',
  'policy-break-glass-chain',
  'release-outside-policy',
  'release-test-key-scope',
  'approval-signer-outside',
  'approval-binding',
  'approval-replayed',
  'approval-expired',
  ...policyRuleCodes,
]

const checkerOf: Record<ChainCase['kind'], (value: unknown) => Checked<unknown>> = {
  policy: checkTrustPolicy,
  'break-glass': checkTrustPolicy,
  release: checkRelease,
  approval: checkApprovalStatement,
}
const typeOf = (kind: ChainCase['kind']): PayloadType =>
  chain.payload_types[kind === 'break-glass' ? 'policy' : kind]

const keysOf = (
  policy: Json,
): { keyid: string; scheme: 'ecdsa-p256-sha256'; publicKeyPem: string }[] =>
  (policy.keys as { key_id: string; public_key: string }[]).map((one) => ({
    keyid: one.key_id,
    scheme: 'ecdsa-p256-sha256',
    publicKeyPem: createPublicKey({
      key: Buffer.from(one.public_key, 'base64'),
      format: 'der',
      type: 'spki',
    }).export({ format: 'pem', type: 'spki' }),
  }))

// @obligation AC-34
void test('AC-34: the C10 chain kit regenerates byte for byte', () => {
  assert.equal(
    regenerated('scripts/make-policy-chain-kit.ts'),
    read('conformance/c10-chain/cases.json'),
  )
})

// @obligation AC-34
void test('AC-34: every C10 chain case validates, names a frozen code and is signed as it says', async () => {
  assert.ok(chain.cases.length >= 30)
  for (const one of chain.cases) {
    assert.ok(checkTrustPolicy(one.current).ok, `${one.name} current`)
    const envelope = envelopeOfBundle(new TextEncoder().encode(one.bundle))
    assert.equal(envelope.payloadType, typeOf(one.kind), one.name)
    const document = JSON.parse(Buffer.from(envelope.payload, 'base64').toString()) as Json
    const ruleCase = (policyRuleCodes as readonly string[]).includes(one.code ?? '')
    if (ruleCase) {
      assert.equal(checkTrustPolicy(document).ok, false, `${one.name} breaks a rule`)
      assert.ok(readTrustPolicy(document).ok, `${one.name} reads`)
    } else {
      assert.ok(checkerOf[one.kind](document).ok, `${one.name} document`)
    }
    assert.equal(one.verdict === 'accept', one.code === undefined, one.name)
    if (one.code !== undefined) assert.ok(chainCodes.includes(one.code), `${one.name} ${one.code}`)
    const known = [
      ...keysOf(one.current),
      ...(one.kind === 'release' || one.kind === 'approval' ? [] : keysOf(document)),
    ]
    for (const signature of envelope.signatures) {
      const key = known.find((k) => k.keyid === signature.keyid)
      if (key === undefined) continue
      const single = JSON.stringify({ ...envelope, signatures: [signature] })
      const verified = await verifyEnvelope(single, {
        payloadType: envelope.payloadType,
        keys: [key],
      })
      assert.ok(verified.ok, `${one.name} ${signature.keyid}`)
    }
  }
  const outside = chain.cases.find((one) => one.name === 'outside-key')
  assert.ok(outside !== undefined)
  const signer = envelopeOfBundle(new TextEncoder().encode(outside.bundle)).signatures[0]?.keyid
  assert.ok(!keysOf(outside.current).some((key) => key.keyid === signer))
})

// @obligation UE-03
// @obligation AC-59
void test('UE-03 AC-59: the C10 kit refuses calls naming another environment, a duplicate pair and runs over the plan', () => {
  const codeOf = (name: string): string | undefined =>
    chain.cases.find((one) => one.name === name)?.code
  assert.equal(codeOf('calls-unknown-environment'), 'policy-calls-unknown-environment')
  assert.equal(codeOf('calls-duplicate-pair'), 'policy-calls-duplicate')
  assert.equal(codeOf('runs-over-plan-limit'), 'policy-runs-over-limit')
  const accepted = chain.cases.find((one) => one.name === 'limits-and-calls-accepted')
  assert.equal(accepted?.verdict, 'accept')
  for (const one of chain.cases) {
    assert.ok(
      !JSON.stringify(one.current).includes('"people":'),
      `${one.name} has no inline people`,
    )
  }
})

interface ProjectionCase {
  name: string
  plans: Json[]
  projection: Json
}

// @obligation AC-34
void test('AC-34: the projection kit regenerates byte for byte and each projection fits C8', () => {
  const text = read('conformance/projection/cases.json')
  assert.equal(regenerated('scripts/make-projection-kit.ts'), text)
  const kit = JSON.parse(text) as { rules: string[]; cases: ProjectionCase[] }
  assert.ok(kit.rules.length >= 9)
  const release = JSON.parse(read('conformance/release/pass/source-target.json')) as Json
  for (const one of kit.cases) {
    const result = checkRelease({ ...release, projection: one.projection })
    assert.ok(result.ok, one.name)
    const agents = (one.projection.agents as Json[]).map((agent) => agent.name)
    assert.deepEqual(agents, one.plans.map((plan) => plan.agent).sort(), one.name)
  }
})

// @obligation AC-34
void test('AC-34: the image layout golden is the B26 agent Dockerfile with its defaults', () => {
  assert.equal(
    read('conformance/image-layout/Dockerfile'),
    [
      'FROM baori-runtime:latest',
      'COPY .baori/plans /var/task/plans',
      'COPY .baori/entries.json /var/task/entries.json',
      'COPY .baori/tools.json /var/task/tools.json',
      'USER 2000:2000',
      'EXPOSE 4317',
      'CMD [ "bootstrap" ]',
      '',
    ].join('\n'),
  )
})
