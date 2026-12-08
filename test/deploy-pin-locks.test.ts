import assert from 'node:assert/strict'
import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import {
  connectorRef,
  keyPair,
  locksFile,
  PIN,
  projectRoot,
  run,
  runtimeRef,
  signatureFile,
  tempDir,
} from './deploy-clouds/pin-support.js'

// @obligation AC-12
void test('AC-12: fill also takes the signatures and locks of the signed release, and refuses a key inside the repository', async () => {
  const release = keyPair()
  const root = projectRoot(release.publicPem)
  const signed = run(
    'fill',
    '--root',
    root,
    '--runtime',
    runtimeRef,
    '--connector',
    connectorRef,
    '--runtime-signature',
    signatureFile(release.privatePem, runtimeRef),
    '--connector-signature',
    signatureFile(release.privatePem, connectorRef),
    '--runtime-locks',
    await locksFile(release, runtimeRef),
    '--connector-locks',
    await locksFile(release, connectorRef),
  )
  assert.equal(signed.status, 0, signed.stderr)
  const pin = JSON.parse(readFileSync(join(root, PIN), 'utf8')) as { runtime: { locks: unknown[] } }
  assert.equal(pin.runtime.locks.length, 2)
  const inside = join(root, 'release.key')
  writeFileSync(inside, release.privatePem)
  const refused = run(
    'fill',
    '--root',
    root,
    '--runtime',
    runtimeRef,
    '--connector',
    connectorRef,
    '--key',
    inside,
    '--locks-key',
    release.locksPath,
  )
  assert.equal(refused.status, 1)
  assert.match(refused.stderr, /inside the repository/)
  assert.ok(!refused.stderr.includes('PRIVATE'), 'the refusal prints no key material')
})

// @obligation AC-13
void test('AC-13: a pin with one lock, or locks of another generation, is refused and nothing is written', async () => {
  const release = keyPair()
  const other = keyPair()
  const root = projectRoot(release.publicPem)
  const before = readFileSync(join(root, PIN), 'utf8')
  const one = join(tempDir('locks'), 'one.json')
  const both = JSON.parse(readFileSync(await locksFile(release, runtimeRef), 'utf8')) as unknown[]
  writeFileSync(one, JSON.stringify(both.slice(0, 1)))
  for (const runtimeLocks of [one, await locksFile(other, runtimeRef)]) {
    const refused = run(
      'fill',
      '--root',
      root,
      '--runtime',
      runtimeRef,
      '--connector',
      connectorRef,
      '--runtime-signature',
      signatureFile(release.privatePem, runtimeRef),
      '--connector-signature',
      signatureFile(release.privatePem, connectorRef),
      '--runtime-locks',
      runtimeLocks,
      '--connector-locks',
      await locksFile(release, connectorRef),
    )
    assert.equal(refused.status, 1)
    assert.match(refused.stderr, /runtime locks do not both verify.*Nothing was written/)
    assert.equal(readFileSync(join(root, PIN), 'utf8'), before)
  }
  const lockless = run(
    'fill',
    '--root',
    root,
    '--runtime',
    runtimeRef,
    '--connector',
    connectorRef,
    '--key',
    release.privatePath,
  )
  assert.equal(lockless.status, 1)
  assert.match(lockless.stderr, /Give --runtime-locks from the signed release/)
})

// @obligation AC-14
void test('AC-14: check refuses a filled pin that lost one of Baori’s locks, naming the part', () => {
  const release = keyPair()
  const root = projectRoot(release.publicPem, {
    'packages/mcp/src/docs/docs-key.pub': release.publicPem,
    'runtime/internal/learning/licence/keys.json': JSON.stringify({
      keys: { momo: { public_key: release.publicPem } },
    }),
  })
  const flags = ['--root', root, '--runtime', runtimeRef, '--connector', connectorRef]
  run('fill', ...flags, '--key', release.privatePath, '--locks-key', release.locksPath)
  const pin = JSON.parse(readFileSync(join(root, PIN), 'utf8')) as {
    runtime: { locks: unknown[] }
  }
  pin.runtime.locks = pin.runtime.locks.slice(0, 1)
  writeFileSync(join(root, PIN), JSON.stringify(pin))
  const lacking = run('check', '--root', root, '--scan', 'off')
  assert.equal(lacking.status, 1)
  assert.match(lacking.stderr, /runtime does not carry both of Baori's release locks/)
})
