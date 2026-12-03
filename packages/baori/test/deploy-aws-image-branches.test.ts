import assert from 'node:assert/strict'
import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import type { DeploySeams, RunDeploy } from '../src/cli/deploy/deploy-command.js'
import { deployCommand } from '../src/cli/deploy/deploy-command.js'
import type { DeployFlags } from '../src/cli/deploy/deploy-flags.js'
import { baseVariableOf, imageTargetOf } from '../src/cli/deploy/image-targets.js'
import { preflight, repositoryOfBase } from '../src/cli/deploy/image/aws-prereq.js'
import { checkTargetFlags, recordRelease } from '../src/cli/deploy/image/cloud-image.js'
import { folder } from './ship/release-support.js'
import { answer, localId } from './ship/deploy-aws-image-facts.js'
import { kit } from './ship/deploy-aws-image-support.js'

// @obligation AC-20 AC-24

const pushing = (said: Record<string, unknown>, inner: RunDeploy | undefined): RunDeploy => {
  return (args) =>
    args.includes('--push')
      ? Promise.resolve(answer(said))
      : (inner?.(args) ?? Promise.reject(new Error('no runner')))
}

void test('AC-24: a docker build that fails is said as the build step with its code and nothing is pushed', async () => {
  const k = kit()
  try {
    const seams: DeploySeams = {
      ...k.seams,
      buildImage: () => Promise.reject(new Error('docker daemon went away')),
    }
    await assert.rejects(deployCommand(k.flags, k.p.io, seams), (error: Error) => {
      assert.match(error.message, /image-build-failed/u)
      assert.match(error.message, /docker daemon went away/u)
      return true
    })
    assert.ok(!k.go.some((call) => call.includes('--push')))
  } finally {
    k.p.drop()
  }
})

void test('AC-24: a push that answers a malformed image is refused as unreadable before anything is signed', async () => {
  const k = kit()
  try {
    const seams: DeploySeams = {
      ...k.seams,
      runDeploy: pushing({ pushed: 'my-agent:latest' }, k.seams.runDeploy),
    }
    await assert.rejects(deployCommand(k.flags, k.p.io, seams), /push-unreadable/u)
    assert.equal(k.signed.length, 0)
  } finally {
    k.p.drop()
  }
})

void test('AC-24: a push that answers no image at all is refused as unreadable', async () => {
  const k = kit()
  try {
    const seams: DeploySeams = { ...k.seams, runDeploy: pushing({}, k.seams.runDeploy) }
    await assert.rejects(deployCommand(k.flags, k.p.io, seams), /push-unreadable/u)
  } finally {
    k.p.drop()
  }
})

void test('AC-24: a built image over the size ceiling prints its warning and the deploy still goes on', async () => {
  const k = kit()
  try {
    const seams: DeploySeams = {
      ...k.seams,
      buildImage: (request) =>
        Promise.resolve({ tag: request.tag, digest: localId, bytes: 5 * 1024 * 1024 * 1024 }),
    }
    await deployCommand(k.flags, k.p.io, seams)
    assert.ok(k.p.io.errors.length > 0)
    assert.ok(k.go.some((call) => call.includes('--image')))
  } finally {
    k.p.drop()
  }
})

void test('AC-24: the build tag is stamped from the default clock when no clock seam is given', async () => {
  const k = kit()
  try {
    const tags: string[] = []
    const seams: DeploySeams = {
      ...k.seams,
      buildImage: (request) => {
        tags.push(request.tag)
        return Promise.resolve({ tag: request.tag, digest: localId, bytes: 1024 })
      },
    }
    await deployCommand(k.flags, k.p.io, seams)
    assert.match(tags[0] ?? '', /:agent-\d+$/u)
  } finally {
    k.p.drop()
  }
})

void test('AC-24: a clock seam stamps the build tag and the interrupt seam is stopped after the deploy', async () => {
  const k = kit()
  try {
    const tags: string[] = []
    const stops: string[] = []
    const seams: DeploySeams = {
      ...k.seams,
      clock: () => new Date(1_700_000_000_000),
      interrupt: () => () => void stops.push('stopped'),
      buildImage: (request) => {
        tags.push(request.tag)
        return Promise.resolve({ tag: request.tag, digest: localId, bytes: 1024 })
      },
    }
    await deployCommand(k.flags, k.p.io, seams)
    assert.match(tags[0] ?? '', /:agent-1700000000000$/u)
    assert.deepEqual(stops, ['stopped'])
  } finally {
    k.p.drop()
  }
})

const flagsFor = (extra: Partial<DeployFlags>): DeployFlags => ({
  target: 'aws',
  environment: 'production',
  estimate: false,
  ...extra,
})

void test('AC-24: the repository of a base image drops a tag, a digest and keeps a registry port', () => {
  assert.equal(repositoryOfBase('repo.example/agent:v1'), 'repo.example/agent')
  assert.equal(
    repositoryOfBase(`repo.example/agent@sha256:${'a'.repeat(64)}`),
    'repo.example/agent',
  )
  assert.equal(repositoryOfBase('localhost:5000/agent'), 'localhost:5000/agent')
})

void test('AC-24: the preflight refuses a missing key file, a missing public key, an unset repository, no docker and no cosign, each with its sentence', async () => {
  const f = folder()
  try {
    const io = { cwd: f.root, out: () => undefined, err: () => undefined }
    const tool =
      (missing: string): NonNullable<DeploySeams['tool']> =>
      (name) =>
        name === missing
          ? Promise.reject(new Error('not found'))
          : Promise.resolve({ stdout: '', stderr: '', code: 0 })
    const env = (name: string): string | undefined =>
      name.endsWith('_BASE_IMAGE') ? 'repo.example/agent' : undefined
    const flags = flagsFor({ signKey: 'cosign.key' })
    await assert.rejects(preflight(flags, io, { env, tool: tool('') }), /cosign private key file/u)
    writeFileSync(join(f.root, 'cosign.key'), 'fake')
    await assert.rejects(
      preflight(flags, io, { env, tool: tool('') }),
      /public key beside --sign-key/u,
    )
    writeFileSync(join(f.root, 'cosign.pub'), 'fake')
    for (const target of ['aws', 'azure', 'gcp', 'digitalocean'])
      await assert.rejects(
        preflight(flagsFor({ target, signKey: 'cosign.key' }), io, {
          env: () => undefined,
          tool: tool(''),
        }),
        /Set BAORI_\w+_BASE_IMAGE to that repository, for example/u,
      )
    await assert.rejects(preflight(flags, io, { env, tool: tool('docker') }), /docker/u)
    await assert.rejects(preflight(flags, io, { env, tool: tool('cosign') }), /cosign/u)
    await preflight(flags, io, { env, tool: tool('') })
  } finally {
    f.drop()
  }
})

void test('AC-24: the flags a target cannot take are refused and the ones it needs are demanded', () => {
  const refused: readonly [Partial<DeployFlags>, RegExp][] = [
    [{ target: 'server', account: '1' }, /account/u],
    [{ target: 'server', region: 'r' }, /region/u],
    [{ target: 'server', signKey: 'k' }, /sign-key/u],
    [{ state: 's', signKey: 'k' }, /state/u],
    [{ target: 'azure', state: 's', signKey: 'k' }, /state/u],
    [{ account: '1', region: 'r' }, /sign-key/u],
    [{ signKey: 'k', region: 'r' }, /account/u],
    [{ target: 'azure', signKey: 'k' }, /region/u],
    [{ target: 'azure', signKey: 'k', region: 'r', credentials: 'SECRET' }, /never a value/u],
  ]
  for (const [extra, said] of refused)
    assert.throws(() => {
      checkTargetFlags(flagsFor(extra))
    }, said)
  assert.doesNotThrow(() => {
    checkTargetFlags(flagsFor({ target: 'server' }))
  })
  assert.doesNotThrow(() => {
    checkTargetFlags(flagsFor({ estimate: true, account: '1', region: 'r' }))
  })
  assert.doesNotThrow(() => {
    checkTargetFlags(flagsFor({ signKey: 'k', account: '1', region: 'r', credentials: 'SECRET' }))
  })
})

void test('AC-24: a release that cannot be recorded is said on stderr, and one with a migration is kept with it', () => {
  const f = folder()
  try {
    const errors: string[] = []
    const io = { cwd: f.root, out: () => undefined, err: (line: string) => void errors.push(line) }
    const keyFile = join(f.root, 'cosign.pub')
    const release = {
      flags: flagsFor({}),
      io,
      seams: {},
      pushed: `repo.example/agent@sha256:${'1'.repeat(64)}`,
      digest: `sha256:${'1'.repeat(64)}`,
      runtime: `sha256:${'2'.repeat(64)}`,
      payload: '{}',
      signature: 'fake-signature',
      keyFile,
      pinBundle: { image: 'x', payload: 'eA==', signature: 'fake' },
    }
    recordRelease(release)
    assert.match(errors.join('\n'), /deployed but was not recorded for rollback/u)
    writeFileSync(keyFile, 'fake-public-key')
    recordRelease({ ...release, migration: { level: 2, breaking: false } })
    assert.equal(errors.length, 1)
    const kept = readFileSync(join(f.root, '.baori/releases/aws-production.json'), 'utf8')
    assert.match(kept, /"level": 2/u)
  } finally {
    f.drop()
  }
})

void test('AC-24: a target that is not an agent image target has no image target and the AWS base variable', () => {
  assert.equal(imageTargetOf(undefined), undefined)
  assert.equal(baseVariableOf(undefined), 'BAORI_AWS_BASE_IMAGE')
})
