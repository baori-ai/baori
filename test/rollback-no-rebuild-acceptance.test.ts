import assert from 'node:assert/strict'
import { existsSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { test } from 'node:test'

import {
  recordDeploy,
  recordPath,
} from '../packages/baori/src/cli/deploy/release/release-history.js'
import type { Release } from '../packages/baori/src/cli/deploy/release/release-record.js'
import { main } from '../packages/baori/src/cli/main.js'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

const repo = 'registry.example.test/my-agent'
const runtime = `sha256:${'e'.repeat(64)}`
const digestOf = (n: number): string => `sha256:${n.toString(16).repeat(64)}`

function releaseOf(n: number): Release {
  const payload = JSON.stringify({ optional: { 'baori.runtime-digest': runtime } })
  return {
    image: `${repo}@${digestOf(n)}`,
    digest: digestOf(n),
    runtimeDigest: runtime,
    payload: Buffer.from(payload).toString('base64'),
    signature: 'fake-signature',
    publicKey: 'fake-public-key',
    pinBundle: {
      image: `${repo}@${runtime}`,
      payload: 'ZmFrZQ==',
      signature: 'fake-pin-signature',
    },
    at: '2026-11-28T10:00:00.000Z',
  }
}

const folder = (): { root: string; drop: () => void } => {
  const root = mkdtempSync(join(tmpdir(), 'baori-rollback-acc-'))
  return {
    root,
    drop: () => {
      rmSync(root, { recursive: true, force: true })
    },
  }
}

const ok = { ok: true, step: 'deploy', code: '', message: '', recover: '', digest: '' }
const awsFlags = ['--target', 'aws', '--account', '123456789012', '--region', 'eu-west-3']

// @obligation AC-26
// @obligation SV-40
// @obligation AC-27
// @obligation SV-41
// @obligation AC-28
// @obligation AC-29
void test('AC-26 and AC-27: two deploys are recorded and baori rollback --target redeploys the first with no build, push or sign', async () => {
  const f = folder()
  try {
    for (const n of [0, 1])
      recordDeploy({
        root: f.root,
        target: 'aws',
        environment: 'production',
        release: releaseOf(n),
      })
    assert.ok(existsSync(recordPath({ root: f.root, target: 'aws', environment: 'production' })))
    const calls: string[][] = []
    const forbidden = (): never => {
      throw new Error('a rollback must not build, push or sign')
    }
    writeFileSync(join(f.root, 'cosign.pub'), 'fake-customer-public-key\n')
    const said: string[] = []
    const code = await main(
      ['rollback', ...awsFlags, '--sign-key', join(f.root, 'cosign.key')],
      { cwd: f.root, out: (line) => said.push(line), err: (line) => said.push(line) },
      {
        buildGuard: forbidden,
        buildImage: forbidden,
        signImage: forbidden,
        runDeploy: (args) => {
          calls.push([...args])
          return Promise.resolve({ code: 0, stdout: JSON.stringify(ok), stderr: '' })
        },
      },
    )
    assert.equal(code, 0, said.join('\n'))
    const call = calls[0] ?? []
    assert.equal(calls.length, 1)
    assert.ok(call.includes('--rollback-kept'))
    assert.equal(call[call.indexOf('--rollback-digest') + 1], digestOf(0))
    assert.equal(call[call.indexOf('--image-key') + 1], join(f.root, 'cosign.pub'))
    assert.equal(call[call.indexOf('--root') + 1], f.root)
    assert.ok(!call.includes('--push'))
  } finally {
    f.drop()
  }
})
