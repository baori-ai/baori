import assert from 'node:assert/strict'
import { mkdtempSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import type { RunTool, ToolRun } from '../src/cli/build/image/run-tool.js'
import { verifyWith, type VerifyImage } from '../src/cli/build/image/cosign.js'
import { deployCommand, type RunDeploy } from '../src/cli/deploy/deploy-command.js'
import type { DeployFlags } from '../src/cli/deploy/deploy-flags.js'
import { payloadOf } from '../src/cli/ship/simple-signing.js'
import { keep } from './cli-support.js'

const digest = `sha256:${'cd'.repeat(32)}`
const image = `shop@${digest}`
const signature = 'MEUCIQDsecretsignaturebytes0000000000000000000000000000000AiB='
const bundle = JSON.stringify({
  mediaType: 'application/vnd.dev.sigstore.bundle.v0.3+json',
  messageSignature: { signature },
})
const keyBody =
  '-----BEGIN PUBLIC KEY-----\nMFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAEsecret\n-----END PUBLIC KEY-----'

function files(payload: string, signed: string): Pick<DeployFlags, 'payload' | 'signature'> {
  const folder = mkdtempSync(join(tmpdir(), 'baori-image-check-'))
  writeFileSync(join(folder, 'payload.json'), payload)
  writeFileSync(join(folder, 'signature'), signed)
  return { payload: join(folder, 'payload.json'), signature: join(folder, 'signature') }
}

const deployed = JSON.stringify({
  ok: true,
  step: 'deploy',
  code: '',
  message: '',
  recover: '',
  digest,
})

interface Checked {
  readonly code: string | undefined
  readonly message: string
  readonly sent: readonly (readonly string[])[]
}

async function check(
  given: Pick<DeployFlags, 'payload' | 'signature'>,
  verifyImage: VerifyImage,
): Promise<Checked> {
  const sent: string[][] = []
  const runDeploy: RunDeploy = (args) => {
    sent.push([...args])
    return Promise.resolve({ stdout: deployed, stderr: '', code: 0 })
  }
  const flags: DeployFlags = {
    target: 'server',
    key: 'k.pub',
    image,
    environment: 'production',
    rollback: false,
    estimate: false,
    ...given,
  }
  try {
    await deployCommand(flags, keep(tmpdir()), { verifyImage, runDeploy })
    return { code: undefined, message: '', sent }
  } catch (error) {
    const failed = error as { code?: string; message: string }
    return { code: failed.code, message: failed.message, sent }
  }
}

const yes: VerifyImage = () => Promise.resolve(true)

// @obligation AC-33
// @obligation AC-34
void test('AC-33 AC-34: a failed image check names which check failed and carries no key or signature bytes', async () => {
  const good = payloadOf('shop', digest)
  const cases: [string, Pick<DeployFlags, 'payload' | 'signature'>, VerifyImage, string][] = [
    ['signature format', files(good, '{"signature":1}'), yes, 'deploy-signature-unreadable'],
    ['signature format', files(good, 'not base64 at all!'), yes, 'deploy-signature-unreadable'],
    [
      'payload digest',
      files(payloadOf('shop', `sha256:${'ab'.repeat(32)}`), bundle),
      yes,
      'deploy-payload-digest',
    ],
    ['payload digest', files('{', bundle), yes, 'deploy-payload-digest'],
    [
      'cosign run',
      files(good, bundle),
      () => Promise.reject(new Error('cosign could not be run: spawn cosign ENOENT')),
      'deploy-cosign-failed',
    ],
    ['key', files(good, bundle), () => Promise.resolve(false), 'deploy-wrong-key'],
  ]
  for (const [name, given, verify, code] of cases) {
    const got = await check(given, verify)
    assert.equal(got.code, code, `${name}: ${got.message}`)
    assert.equal(got.sent.length, 0, `${name} ran the Go command`)
    assert.ok(!got.message.includes(signature.slice(0, 16)), `${name} carries the signature`)
    assert.ok(!got.message.includes('PUBLIC KEY'), `${name} carries key material`)
  }
})

// @obligation AC-35
void test('AC-35: a bundle and a plain base64 signature both pass, and the Go command gets the file as given', async () => {
  const good = payloadOf('shop', digest)
  for (const [signed, form] of [
    [bundle, 'bundle'],
    [signature, 'base64'],
  ] as const) {
    const forms: string[] = []
    const got = await check(files(good, signed), ({ form: asked }) => {
      forms.push(asked ?? 'bundle')
      return Promise.resolve(true)
    })
    assert.equal(got.code, undefined, got.message)
    assert.deepEqual(forms, [form])
    assert.equal(got.sent.length, 1)
  }
})

function runner(answer: Partial<{ code: number; stderr: string; missing: boolean }>): {
  run: RunTool
  calls: ToolRun[]
} {
  const calls: ToolRun[] = []
  return {
    calls,
    run: (_name, run) => {
      calls.push(run)
      if (answer.missing === true) return Promise.reject(new Error('spawn cosign ENOENT'))
      return Promise.resolve({ stdout: '', stderr: answer.stderr ?? '', code: answer.code ?? 0 })
    },
  }
}

void test('AC-33: cosign verify-blob is given the bundle or the base64 signature, and a run that fails is not a wrong key', async () => {
  const request = { digest: 'payload', keyPath: '/keys/k.pub', signature: bundle }
  const bundled = runner({})
  assert.equal(await verifyWith(bundled.run)(request), true)
  assert.ok(bundled.calls[0]?.args.includes('--bundle') === true)
  const plain = runner({})
  assert.equal(await verifyWith(plain.run)({ ...request, signature, form: 'base64' }), true)
  assert.ok(plain.calls[0]?.args.includes('--signature') === true)
  const refused = runner({
    code: 1,
    stderr: 'Error: invalid signature when validating ASN.1 encoded signature',
  })
  assert.equal(await verifyWith(refused.run)(request), false)
  await assert.rejects(
    verifyWith(runner({ missing: true }).run)(request),
    /cosign could not be run/,
  )
  await assert.rejects(
    verifyWith(runner({ code: 1, stderr: `loading /keys/k.pub: ${keyBody}` }).run)(request),
    (error: Error) =>
      error.message.includes('cosign verify-blob failed') &&
      !error.message.includes('/keys/k.pub') &&
      !error.message.includes('PUBLIC KEY'),
  )
})
