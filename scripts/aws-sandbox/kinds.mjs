// The steps that read before they delete: emptying a versioned bucket, pruning a policy's old versions and clearing
// the keys and MFA devices a person added to the operator before the user can be deleted.
import { call } from './execute.mjs'

const BATCH = '1000'

/** The most batches one bucket is given: a million versions, far past what a sandbox test leaves. */
const MAX_BATCHES = 1000

const json = (text) => (text === null || text.trim() === '' ? {} : JSON.parse(text))

/** Deletes one batch and stops the run naming the bucket when S3 refuses any delete in it. */
const deleteBatch = ({ region, step, runner }, objects) => {
  const batch = JSON.stringify({ Objects: objects, Quiet: true })
  const argv = ['aws', 's3api', 'delete-objects', '--bucket', step.bucket, '--delete', batch]
  const errors = json(call(runner, [...argv, '--output', 'json', ...region], step)).Errors ?? []
  if (errors.length === 0) return
  const [first] = errors
  throw new Error(
    `${step.resource}: ${String(errors.length)} of ${String(objects.length)} deletes refused, first ` +
      `${String(first.Key)} ${String(first.Code)}: ${String(first.Message)}`,
  )
}

/** Deletes every object version and delete marker of a bucket, a batch at a time, until none is left. A delete S3
 * refuses, or a bucket still not empty after MAX_BATCHES, stops the run naming the bucket instead of looping. */
const emptyBucket = (inputs) => (step, runner) => {
  const region = ['--region', inputs.region]
  const list = [
    'aws',
    's3api',
    'list-object-versions',
    '--bucket',
    step.bucket,
    '--max-items',
    BATCH,
  ]
  for (let round = 0; round < MAX_BATCHES; round += 1) {
    const read = json(call(runner, [...list, '--output', 'json', ...region], step))
    const objects = [...(read.Versions ?? []), ...(read.DeleteMarkers ?? [])].map(
      ({ Key, VersionId }) => ({ Key, VersionId }),
    )
    if (objects.length === 0) return
    deleteBatch({ region, step, runner }, objects)
  }
  throw new Error(`${step.resource}: still not empty after ${String(MAX_BATCHES)} batches`)
}

/** Deletes every version of a policy but its default, so a new version fits and the policy can be deleted. */
const pruneVersions = (inputs) => (step, runner) => {
  const region = ['--region', inputs.region]
  const list = [
    'aws',
    'iam',
    'list-policy-versions',
    '--policy-arn',
    step.arn,
    '--output',
    'json',
    ...region,
  ]
  const versions = json(call(runner, list, step)).Versions ?? []
  for (const version of versions.filter((one) => !one.IsDefaultVersion)) {
    const remove = [
      'iam',
      'delete-policy-version',
      '--policy-arn',
      step.arn,
      '--version-id',
      version.VersionId,
    ]
    call(runner, ['aws', ...remove, ...region], step)
  }
}

/** Removes the access keys, MFA devices and console password a person gave the operator; a virtual MFA device is
 * deleted too, with a not-found answer counted as done, since it outlives its user. */
const clearUser = (inputs) => (step, runner) => {
  const tail = ['--user-name', step.user, '--region', inputs.region]
  const keys = json(
    call(runner, ['aws', 'iam', 'list-access-keys', ...tail, '--output', 'json'], step),
  )
  for (const key of keys.AccessKeyMetadata ?? []) {
    call(
      runner,
      ['aws', 'iam', 'delete-access-key', '--access-key-id', key.AccessKeyId, ...tail],
      step,
    )
  }
  const devices = json(
    call(runner, ['aws', 'iam', 'list-mfa-devices', ...tail, '--output', 'json'], step),
  )
  for (const device of devices.MFADevices ?? []) {
    call(
      runner,
      ['aws', 'iam', 'deactivate-mfa-device', '--serial-number', device.SerialNumber, ...tail],
      step,
    )
    if (!device.SerialNumber.startsWith('arn:')) continue
    call(
      runner,
      [
        ...['aws', 'iam', 'delete-virtual-mfa-device', '--serial-number', device.SerialNumber],
        ...['--region', inputs.region],
      ],
      { ...step, missingOk: true },
    )
  }
  call(runner, ['aws', 'iam', 'delete-login-profile', ...tail], { ...step, missingOk: true })
}

/** The name part of a virtual MFA device's serial, arn:aws:iam::<account>:mfa/<name>. */
const deviceName = (serial) => serial.slice(serial.indexOf(':mfa/') + ':mfa/'.length)

/**
 * Deletes the virtual MFA devices a sandbox setup left behind: unassigned, and named with the sandbox prefix
 * (step.prefix). A device assigned to anyone, or one the sandbox did not name, is left alone.
 */
const clearUnassignedMfa = (inputs) => (step, runner) => {
  const list = ['aws', 'iam', 'list-virtual-mfa-devices', '--assignment-status', 'Unassigned']
  const devices = json(call(runner, [...list, '--region', inputs.region, '--output', 'json'], step))
  for (const device of devices.VirtualMFADevices ?? []) {
    const serial = device.SerialNumber ?? ''
    if (device.User !== undefined || !serial.includes(':mfa/')) continue
    if (!deviceName(serial).startsWith(step.prefix)) continue
    call(
      runner,
      [
        ...['aws', 'iam', 'delete-virtual-mfa-device', '--serial-number', serial],
        ...['--region', inputs.region],
      ],
      { ...step, missingOk: true },
    )
  }
}

/** The composite steps for one region. */
export const kindsFor = (inputs) => ({
  'empty-bucket': emptyBucket(inputs),
  'prune-policy-versions': pruneVersions(inputs),
  'clear-user': clearUser(inputs),
  'clear-unassigned-mfa': clearUnassignedMfa(inputs),
})
