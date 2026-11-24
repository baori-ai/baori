import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Inputs, Step } from './aws-sandbox/harness.js'
import { ACCOUNT, flag, inputsFor, load } from './aws-sandbox/harness.js'

// The composite steps that read before they delete: a bucket emptied in bounded batches and the operator's MFA devices.

const sweepInputs = (): Promise<Inputs> => inputsFor(['sweep', '--account', ACCOUNT])

type Kind = (step: Step, runner: (argv: string[]) => object) => void
const kinds = async (): Promise<Record<string, Kind | undefined>> => {
  const { kindsFor } = await load<{ kindsFor: (inputs: Inputs) => Record<string, Kind> }>(
    'aws-sandbox/kinds.mjs',
  )
  return kindsFor(await sweepInputs())
}
const ok = (stdout: object): object => ({ status: 0, stdout: JSON.stringify(stdout), stderr: '' })
const bucketStep = {
  resource: 'bucket baori-done-env-1',
  kind: 'empty-bucket',
  bucket: 'baori-done-env-1',
}

void test('AC-12: emptying a bucket stops naming the bucket when S3 refuses some deletes', async () => {
  const page = {
    Versions: [
      { Key: 'a', VersionId: '1' },
      { Key: 'b', VersionId: '2' },
    ],
  }
  let lists = 0
  const runner = (argv: string[]): object => {
    if (argv[2] === 'list-object-versions') lists += 1
    if (argv[2] === 'delete-objects')
      return ok({
        Errors: [{ Key: 'b', VersionId: '2', Code: 'AccessDenied', Message: 'Access Denied' }],
      })
    return ok(page)
  }
  const empty = (await kinds())['empty-bucket']
  assert.throws(
    () => empty?.(bucketStep, runner),
    /bucket baori-done-env-1: 1 of 2 deletes refused, first b AccessDenied: Access Denied/u,
  )
  assert.equal(lists, 1, 'the refused batch was listed again')
})

void test('AC-12: emptying a bucket that never empties stops after a bounded number of batches', async () => {
  const empty = (await kinds())['empty-bucket']
  let deletes = 0
  const runner = (argv: string[]): object => {
    if (argv[2] === 'delete-objects') deletes += 1
    return ok(argv[2] === 'delete-objects' ? {} : { Versions: [{ Key: 'a', VersionId: '1' }] })
  }
  assert.throws(() => empty?.(bucketStep, runner), /still not empty after 1000 batches/u)
  assert.equal(deletes, 1000)
})

void test('AC-11: teardown deletes the operator virtual MFA device after deactivating it, not-found counting as done', async () => {
  const clear = (await kinds())['clear-user']
  const operator = {
    resource: 'user baori-sandbox-operator',
    kind: 'clear-user',
    user: 'baori-sandbox-operator',
    missingOk: true,
  }
  const virtual = `arn:aws:iam::${ACCOUNT}:mfa/operator-phone`
  const calls: string[][] = []
  const runner = (argv: string[]): object => {
    calls.push(argv)
    if (argv[2] === 'list-mfa-devices')
      return ok({ MFADevices: [{ SerialNumber: virtual }, { SerialNumber: 'GAKT000123' }] })
    if (argv[2] === 'delete-virtual-mfa-device')
      return {
        status: 254,
        stdout: '',
        stderr: 'An error occurred (NoSuchEntity) when calling DeleteVirtualMFADevice',
      }
    if (argv[2] === 'delete-login-profile')
      return { status: 254, stdout: '', stderr: 'An error occurred (NoSuchEntity)' }
    return ok({})
  }
  clear?.(operator, runner)
  const verbs = calls.map((argv) =>
    `${argv[2] ?? ''} ${flag({ resource: '', argv }, '--serial-number') ?? ''}`.trim(),
  )
  assert.deepEqual(
    verbs.filter((verb) => verb.includes('mfa')),
    [
      'list-mfa-devices',
      `deactivate-mfa-device ${virtual}`,
      `delete-virtual-mfa-device ${virtual}`,
      'deactivate-mfa-device GAKT000123',
    ],
  )
  const refused = (argv: string[]): object =>
    argv[2] === 'delete-virtual-mfa-device'
      ? { status: 254, stdout: '', stderr: 'An error occurred (AccessDenied)' }
      : runner(argv)
  assert.throws(() => clear?.(operator, refused), /user baori-sandbox-operator: .*AccessDenied/u)
})
