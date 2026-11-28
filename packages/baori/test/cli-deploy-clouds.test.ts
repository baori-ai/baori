import assert from 'node:assert/strict'
import { test } from 'node:test'

import { payloadWithRuntime } from '../src/cli/deploy/image/aws-steps.js'
import { checkTargetFlags } from '../src/cli/deploy/image/cloud-image.js'
import { rollbackKept } from '../src/cli/deploy/release/rollback-kept.js'
import { rollbackFlagsOf } from '../src/cli/rollback/rollback-flags.js'
import { secretsOf } from '../src/cli/deploy/go-result.js'
import { baseVariableOf, imageTargetOf } from '../src/cli/deploy/image-targets.js'
import { imageHoldsSecret } from '../src/errors/deploy/image-secret.js'

// @obligation AC-59
// @obligation AC-62

const digest = `sha256:${'1'.repeat(64)}`

void test('AC-62: baori rollback --target and --digest parse into a kept image rollback', () => {
  const { kept } = rollbackFlagsOf(['--target', 'gcp', '--digest', digest, '--sign-key', 'k'])
  assert.ok(kept !== undefined)
  assert.deepEqual([kept.target, kept.digest, kept.environment], ['gcp', digest, 'production'])
  assert.equal(rollbackFlagsOf(['--env', 'staging']).kept, undefined)
})

void test('AC-62: a kept image flag without --target, or --to with --target, is refused', () => {
  assert.throws(() => rollbackFlagsOf(['--digest', digest]), /--digest goes with --target/u)
  assert.throws(
    () => rollbackFlagsOf(['--target', 'gcp', '--to', digest]),
    /with --target, name a kept image with --digest/u,
  )
})

void test('AC-62: baori rollback --target refuses a missing key or cloud flag, a credential value or a bad digest before Go runs', async () => {
  const io = { cwd: '/nowhere', out: () => undefined, err: () => undefined }
  const runDeploy = (): never => {
    throw new Error('the Go deploy must not run')
  }
  const base = { target: 'gcp', environment: 'production', account: 'p', region: 'r' }
  const cases: readonly (readonly [object, RegExp])[] = [
    [{ ...base }, /needs --sign-key: the \.pub beside it/u],
    [{ ...base, signKey: 'k', account: undefined }, /--target gcp needs --account/u],
    [{ ...base, signKey: 'k', credentials: 'SECRET' }, /env or env:<PREFIX>, never a value/u],
    [{ ...base, signKey: 'k', digest: 'latest' }, /--digest takes a kept image digest/u],
  ]
  for (const [kept, said] of cases)
    await assert.rejects(rollbackKept({ ...base, ...kept }, io, { runDeploy }), said)
})

void test('AC-59: each cloud names its own base image variable and credential keys, and the server none', () => {
  assert.equal(baseVariableOf('azure'), 'BAORI_AZURE_BASE_IMAGE')
  assert.equal(baseVariableOf('gcp'), 'BAORI_GCP_BASE_IMAGE')
  assert.equal(baseVariableOf('digitalocean'), 'BAORI_DIGITALOCEAN_BASE_IMAGE')
  assert.deepEqual(imageTargetOf('gcp')?.keys, ['GOOGLE_SERVICE_ACCOUNT_KEY'])
  assert.equal(imageTargetOf('server'), undefined)
  assert.equal(imageTargetOf('constructor'), undefined)
})

void test('AC-59: the secrets a cloud deploy hides are the credential keys under its prefix', () => {
  const env = (name: string): string | undefined =>
    ({ P_DIGITALOCEAN_ACCESS_TOKEN: 'fake-token', P_AWS_SECRET_ACCESS_KEY: 'fake-aws' })[name]
  const flags = { target: 'digitalocean', environment: 'production', estimate: false }
  const hidden = secretsOf({ ...flags, credentials: 'env:P_' }, { env })
  assert.ok(hidden.includes('fake-token'))
  assert.ok(!hidden.includes('fake-aws'))
})

void test('AC-59: a cloud accepts env and env:<PREFIX> credentials and an estimate with no --sign-key', () => {
  for (const credentials of ['env', 'env:SANDBOX_'])
    assert.doesNotThrow(() => {
      checkTargetFlags({
        target: 'azure',
        environment: 'production',
        region: 'westeurope',
        credentials,
        estimate: true,
      })
    })
})

void test('AC-26: a payload without a pinned migration binds only the runtime digest', () => {
  const payload = JSON.parse(payloadWithRuntime({ repository: 'r', digest }, digest)) as {
    optional: Record<string, string>
  }
  assert.deepEqual(payload.optional, { 'baori.runtime-digest': digest })
})

void test('a secret found in the image build context has its own catalog code, deploy-image-secret', () => {
  const error = imageHoldsSecret({ file: 'notes.txt', line: 2, detector: 'private key' })
  assert.equal((error as { code?: string }).code, 'deploy-image-secret')
  assert.match(error.message, /notes\.txt, line 2.*\[masked\]/u)
})
