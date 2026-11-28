import assert from 'node:assert/strict'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { deployCommand, type DeploySeams } from '../src/cli/deploy/deploy-command.js'
import { deployFlagsOf } from '../src/cli/deploy/deploy-flags.js'
import { kit, nothingHappened } from './ship/deploy-aws-image-support.js'
import {
  address,
  agentDigest,
  keyBody,
  pemOf,
  localId,
  pin,
  pushed,
  repository,
  runtimeDigest,
  token,
} from './ship/deploy-aws-image-facts.js'

// @obligation AC-7
// @obligation AC-8
// @obligation AC-9
// @obligation LW-03

void test('AC-7: a machine without docker is refused in one sentence before any build, push or cloud call', async () => {
  const k = kit({ docker: false })
  try {
    await assert.rejects(deployCommand(k.flags, k.p.io, k.seams), (error: Error) => {
      assert.match(
        error.message,
        /needs docker, and it is not there\..*Nothing was built, pushed or changed\.$/u,
      )
      return true
    })
    nothingHappened(k)
  } finally {
    k.p.drop()
  }
})

void test('AC-7: a machine without cosign is refused before any build, push or cloud call', async () => {
  const k = kit({ cosign: false })
  try {
    await assert.rejects(
      deployCommand(k.flags, k.p.io, k.seams),
      /needs cosign, and it is not there/u,
    )
    nothingHappened(k)
  } finally {
    k.p.drop()
  }
})

void test('AC-7: a missing --sign-key file, a missing public key and a missing --sign-key are refused before anything runs', async () => {
  const k = kit()
  try {
    const absent = deployFlagsOf([
      '--target',
      'aws',
      '--to',
      address,
      '--presence-key',
      k.p.keyFile,
      '--account',
      '123456789012',
      '--region',
      'eu-west-3',
      '--sign-key',
      join(k.p.root, 'nope.key'),
    ])
    await assert.rejects(
      deployCommand(absent, k.p.io, k.seams),
      /private key file --sign-key names, and it is not there/u,
    )
    writeFileSync(join(k.p.root, 'lone.key'), 'x')
    const lone = deployFlagsOf([
      '--target',
      'aws',
      '--to',
      address,
      '--presence-key',
      k.p.keyFile,
      '--account',
      '123456789012',
      '--region',
      'eu-west-3',
      '--sign-key',
      join(k.p.root, 'lone.key'),
    ])
    await assert.rejects(deployCommand(lone, k.p.io, k.seams), /public key beside --sign-key/u)
    const none = deployFlagsOf([
      '--target',
      'aws',
      '--to',
      address,
      '--presence-key',
      k.p.keyFile,
      '--account',
      '123456789012',
      '--region',
      'eu-west-3',
    ])
    await assert.rejects(
      deployCommand(none, k.p.io, k.seams),
      /needs --sign-key, and none was given/u,
    )
    nothingHappened(k)
  } finally {
    k.p.drop()
  }
})

void test('AC-7: --sign-key on --target server is refused before anything runs', async () => {
  const k = kit({ target: 'server' })
  try {
    await assert.rejects(
      deployCommand(k.flags, k.p.io, k.seams),
      /does not read --sign-key, so it is refused/u,
    )
    nothingHappened(k)
    assert.ok(!existsSync(join(k.p.root, '.baori/trust')))
  } finally {
    k.p.drop()
  }
})

void test('AC-8: deploy runs print-pin, build FROM the pin, push, sign the pushed digest with the runtime digest bound, then deploys with the image flags, and the temp files are gone', async () => {
  const k = kit({
    onDeploy: (self) => {
      const file = self.files[0]
      assert.ok(file !== undefined)
      assert.equal(readFileSync(file.payload, 'utf8'), self.signed[0]?.payload)
      assert.equal(readFileSync(file.signature, 'utf8'), 'c2lnbmF0dXJl')
    },
  })
  try {
    assert.equal(await deployCommand(k.flags, k.p.io, k.seams), 0)
    assert.deepEqual(
      k.events.filter((e) => !e.startsWith('tool:')),
      ['print-pin', 'build', 'push', 'sign', 'deploy'],
    )
    assert.match(
      k.builds[0]?.dockerfile ?? '',
      new RegExp(`^FROM ${pin.replaceAll('.', '\\.')}\\n`, 'u'),
    )
    assert.deepEqual(JSON.parse(k.signed[0]?.payload ?? '{}'), {
      critical: {
        identity: { 'docker-reference': repository },
        image: { 'docker-manifest-digest': agentDigest },
        type: 'cosign container image signature',
      },
      optional: { 'baori.runtime-digest': runtimeDigest },
    })
    assert.ok(!(k.signed[0]?.payload ?? '').includes(localId))
    const last = k.go.at(-1) ?? []
    assert.equal(last[last.indexOf('--image') + 1], pushed)
    assert.equal(last[last.indexOf('--image-key') + 1], join(k.p.root, 'cosign.pub'))
    assert.ok(last.includes('--first-policy-digest'))
    const file = k.files[0]
    assert.ok(file !== undefined)
    assert.ok(!existsSync(file.payload) && !existsSync(file.signature))
    const shown = [...k.p.io.lines, ...k.p.io.errors].join('\n')
    assert.ok(!shown.includes(keyBody) && !shown.includes(k.keyPath))
  } finally {
    k.p.drop()
  }
})

void test('AC-8: an interrupt while the deploy runs drops the temp payload and signature', async () => {
  let interrupt: (() => void) | undefined
  const k = kit({
    onDeploy: (self) => {
      assert.ok(existsSync(self.files[0]?.payload ?? ''))
      interrupt?.()
      throw new Error('interrupted')
    },
  })
  try {
    const seams: DeploySeams = {
      ...k.seams,
      interrupt: (drop) => {
        interrupt = drop
        return () => undefined
      },
    }
    await assert.rejects(deployCommand(k.flags, k.p.io, seams), /interrupted/u)
    const file = k.files[0]
    assert.ok(file !== undefined)
    assert.ok(!existsSync(file.payload) && !existsSync(file.signature))
  } finally {
    k.p.drop()
  }
})

void test('AC-9: a push failure that echoes the registry token never reaches stdout, stderr or the error', async () => {
  const k = kit({ pushSays: `denied with X-Registry-Auth: ${token} for the repository` })
  try {
    await assert.rejects(deployCommand(k.flags, k.p.io, k.seams), (error: Error) => {
      assert.ok(!error.message.includes(token))
      assert.match(error.message, /push-failed/u)
      return true
    })
    assert.ok(![...k.p.io.lines, ...k.p.io.errors].join('\n').includes(token))
    assert.equal(k.signed.length, 0)
  } finally {
    k.p.drop()
  }
})

void test('AC-9: a sign failure that echoes the private key never reaches the error or the output', async () => {
  const k = kit({
    signFails: `cosign failed at KEYPATH: ${pemOf(keyBody)}`,
  })
  try {
    await assert.rejects(deployCommand(k.flags, k.p.io, k.seams), (error: Error) => {
      assert.ok(!error.message.includes(keyBody))
      assert.match(error.message, /image-sign-failed/u)
      return true
    })
    assert.ok(![...k.p.io.lines, ...k.p.io.errors].join('\n').includes(keyBody))
    assert.ok(!k.events.includes('deploy'))
  } finally {
    k.p.drop()
  }
})
