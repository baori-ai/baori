import assert from 'node:assert/strict'
import { generateKeyPairSync } from 'node:crypto'
import { mkdir, stat, writeFile } from 'node:fs/promises'
import { join } from 'node:path'
import { test } from 'node:test'

import { verifyLongLived } from '@baori/contract/crypto'

import { testKeyLocks, testKeySigner, type Laptop } from '../src/index.ts'
import type { ProjectRef } from '../src/types.ts'
import { laptopAt, projectIn, tempFolder } from './signer-support.ts'

interface Fresh {
  readonly home: string
  readonly project: ProjectRef
  readonly laptop: Laptop
  readonly keyPath: string
}

async function fresh(): Promise<Fresh> {
  const base = await tempFolder()
  const home = join(base, 'home')
  await mkdir(home)
  const project = await projectIn(base)
  const keyPath = join(home, '.config', 'baori', 'keys', project.id, 'test-key.pem')
  return { home, project, laptop: laptopAt(home), keyPath }
}

async function captured<T>(run: () => Promise<T>): Promise<{ value: T; printed: string }> {
  const printed: string[] = []
  const out = process.stdout.write.bind(process.stdout)
  const err = process.stderr.write.bind(process.stderr)
  const keep = (chunk: unknown): boolean => {
    printed.push(String(chunk))
    return true
  }
  process.stdout.write = keep
  process.stderr.write = keep
  try {
    return { value: await run(), printed: printed.join('') }
  } finally {
    process.stdout.write = out
    process.stderr.write = err
  }
}

const quietRefusal = (at: Fresh) => (error: unknown) => {
  const sentence = (error as Error).message
  return !sentence.includes(at.home) && sentence.endsWith('then sign again.')
}

// @obligation AC-28
void test('AC-28 FR-11: the test keys sign a long-lived record with both locks of one generation, and it verifies', async () => {
  const at = await fresh()
  const { value: locks, printed } = await captured(() => testKeyLocks(at.project, at.laptop))
  assert.deepEqual(
    locks.generation.map((key) => key.alg),
    ['ecdsa-p256-sha256', 'ml-dsa-65'],
  )
  assert.deepEqual(
    locks.records.map((record) => record.kid),
    locks.generation.map((key) => key.kid),
  )
  const payload = new TextEncoder().encode('{"record":"long-lived"}')
  const sigs = await Promise.all(
    locks.generation.map(async (key) => ({
      keyid: key.kid,
      sig: Buffer.from(await key.sign(payload)).toString('base64'),
    })),
  )
  assert.deepEqual(verifyLongLived(locks.records, payload, sigs), { generation: 'test' })
  assert.throws(() => verifyLongLived(locks.records, payload, sigs.slice(0, 1)))
  const mldsaPath = at.keyPath.replace(/\.pem$/u, '-ml-dsa.pem')
  assert.equal((await stat(mldsaPath)).mode & 0o777, 0o600)
  assert.equal(printed.includes('-----BEGIN'), false)
  assert.equal(JSON.stringify(locks).includes('PRIVATE KEY'), false)
})

// @obligation AC-28
void test('AC-28 FR-11: the test key locks are kept, and the ECDSA lock is the test key signer key', async () => {
  const at = await fresh()
  const first = await testKeyLocks(at.project, at.laptop)
  const second = await testKeyLocks(at.project, at.laptop)
  assert.deepEqual(
    second.records.map((record) => record.kid),
    first.records.map((record) => record.kid),
  )
  const signer = await testKeySigner(at.project, at.laptop)
  const ecdsa = first.records[0]
  assert.equal(ecdsa?.pub, Buffer.from(signer.publicKey, 'base64').toString('base64url'))
})

// @obligation AC-28
void test('AC-28 FR-11: an ML-DSA test key file that is not an ML-DSA-65 key is refused without its path', async () => {
  const at = await fresh()
  await testKeyLocks(at.project, at.laptop)
  const mldsaPath = at.keyPath.replace(/\.pem$/u, '-ml-dsa.pem')
  const rsa = generateKeyPairSync('rsa', { modulusLength: 2048 }).privateKey
  await writeFile(mldsaPath, rsa.export({ type: 'pkcs8', format: 'pem' }))
  await assert.rejects(testKeyLocks(at.project, at.laptop), quietRefusal(at))
  assert.ok((await testKeySigner(at.project, at.laptop)).keyid.startsWith('sha256:'))
})
