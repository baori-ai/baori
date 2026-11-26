import assert from 'node:assert/strict'
import { mkdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { digestOf } from '@baori/contract/signing'

import { policySendCommand, policySendFlagsOf } from '../src/cli/policy/send-command.js'
import { keep } from './cli-support.js'
import {
  bundleOf,
  bundlePath,
  code,
  noCi,
  policyType,
  runtime,
  scratchProject,
} from './egret/policy-send-support.js'

// @obligation AC-25
void test('AC-25: a policy that is missing, mismatched, off schema or not a bundle is refused before any request', async () => {
  const scratch = scratchProject()
  const server = await runtime([[201, '{}']])
  try {
    const flags = policySendFlagsOf(['--to', server.address])
    const run = (): Promise<number> => policySendCommand(flags, keep(scratch.root), { env: noCi })
    await assert.rejects(run(), code('bad-flag', /trust-policy\.sigstore\.json cannot be read/u))
    writeFileSync(join(scratch.root, bundlePath), '{"not":"a bundle"}')
    await assert.rejects(run(), code('bad-flag', /not a signed trust policy bundle/u))
    await bundleOf(scratch, 'application/vnd.baori.release.v1+json')
    await assert.rejects(run(), code('bad-flag', /does not hold a trust policy/u))
    await bundleOf(scratch, policyType, Buffer.from('{"other":1}\n'))
    await assert.rejects(run(), code('bad-flag', /signs a different policy/u))
    const policyFile = join(scratch.root, '.baori/trust/trust-policy.json')
    writeFileSync(policyFile, '{"other":1}\n')
    await bundleOf(scratch)
    await assert.rejects(run(), code('bad-flag', /schema at/u))
    writeFileSync(policyFile, 'not json')
    await bundleOf(scratch)
    await assert.rejects(run(), code('bad-flag', /not JSON/u))
    writeFileSync(
      join(scratch.root, bundlePath),
      `${'-'.repeat(5)}BEGIN PRIVATE KEY${'-'.repeat(5)}${' '.repeat(10)}`,
    )
    await assert.rejects(run(), code('bad-flag', /holds a private key/u))
    writeFileSync(join(scratch.root, bundlePath), Buffer.alloc(262145, 32))
    await assert.rejects(run(), code('bad-flag', /over 256 KiB/u))
    mkdirSync(join(scratch.root, '.baori/trust'), { recursive: true })
    assert.equal(server.seen.length, 0)
  } finally {
    await server.close()
    scratch.drop()
  }
})

// @obligation AC-25
void test('AC-25: an address that answers nothing is refused with a sentence that says what to check', async () => {
  const scratch = scratchProject()
  try {
    await bundleOf(scratch)
    const seams = { env: noCi, fetch: () => Promise.reject(new Error('connect ECONNREFUSED')) }
    await assert.rejects(
      policySendCommand({ to: 'https://agent.example.test' }, keep(scratch.root), seams),
      code('policy-send-refused', /Nothing answered at https:\/\/agent\.example\.test/u),
    )
  } finally {
    scratch.drop()
  }
})

// @obligation AC-70
void test('AC-70: policy:send connects only to the given address, never follows a redirect, and CI opens no connection', async () => {
  const scratch = scratchProject()
  const server = await runtime([[201, '{}']])
  const calls: { url: string; redirect?: string | undefined }[] = []
  try {
    await bundleOf(scratch)
    const spy: typeof fetch = (input, init) => {
      calls.push({
        url: input instanceof Request ? input.url : String(input),
        redirect: init?.redirect,
      })
      return fetch(input, init)
    }
    await policySendCommand({ to: server.address }, keep(scratch.root), { env: noCi, fetch: spy })
    assert.deepEqual(
      calls.map((one) => new URL(one.url).origin),
      [server.address],
    )
    assert.equal(calls[0]?.redirect, 'error')
    assert.equal(server.connections, 1)
    await assert.rejects(
      policySendCommand({ to: server.address }, keep(scratch.root), {
        env: { CI: 'true' },
        fetch: spy,
      }),
      code('policy-send-ci'),
    )
    assert.equal(calls.length, 1)
  } finally {
    await server.close()
    scratch.drop()
  }
})

// @obligation AC-25
void test('AC-25: the output and the request carry no key material', async () => {
  const scratch = scratchProject()
  const server = await runtime([[201, '{}']])
  try {
    await bundleOf(scratch)
    const io = keep(scratch.root)
    await policySendCommand({ to: server.address }, io, { env: noCi })
    const printed = [...io.lines, ...io.errors].join('\n')
    for (const secret of [
      scratch.key.publicDer,
      scratch.key.signer.keyid,
      'PRIVATE KEY',
      scratch.policy,
    ])
      assert.ok(!printed.includes(secret))
    assert.ok(!(server.seen[0]?.body ?? Buffer.alloc(0)).includes('PRIVATE KEY'))
    assert.equal(digestOf(server.seen[0]?.body ?? Buffer.alloc(0)).startsWith('sha256:'), true)
  } finally {
    await server.close()
    scratch.drop()
  }
})
