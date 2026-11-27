import assert from 'node:assert/strict'
import { existsSync, mkdirSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import {
  caseIdDigest,
  erasedPath,
  readErased,
  recordErased,
  sweepErased,
} from '../../src/erase/index.js'
import { casePathsOf } from '../../src/seams/case.js'
import { projectFolder } from '../egret/case-support.js'
import { caseId, seedCase } from './erase-support.js'

const otherId = 'C-01M89HTRXP29V1Q0SWGP814FR6'

const laptop = async (): Promise<{ root: string; fingerprint: string; drop: () => void }> => {
  const root = projectFolder()
  const fingerprint = await seedCase(root)
  return {
    root,
    fingerprint,
    drop: () => {
      rmSync(root, { recursive: true, force: true })
    },
  }
}

const pullRecord = (root: string, record: object): void => {
  mkdirSync(join(root, '.baori'), { recursive: true })
  writeFileSync(join(root, erasedPath), JSON.stringify(record))
}

// @obligation AC-63
void test('AC-63: a second laptop holding the erased case removes it at its next plugin start', async () => {
  const second = await laptop()
  try {
    pullRecord(second.root, { case_id_digests: [caseIdDigest(caseId)], case_fingerprints: [] })
    assert.deepEqual(await sweepErased(second.root), [caseId])
    assert.equal(existsSync(join(second.root, casePathsOf(caseId).real)), false)
    assert.equal(existsSync(join(second.root, casePathsOf(caseId).madeUp)), false)
    assert.deepEqual(await sweepErased(second.root), [])
  } finally {
    second.drop()
  }
})

// @obligation AC-63
void test('AC-63: the sweep also finds a case by the fingerprint a subject erase recorded, and leaves other cases', async () => {
  const second = await laptop()
  try {
    pullRecord(second.root, {
      case_id_digests: [caseIdDigest(otherId)],
      case_fingerprints: [second.fingerprint],
    })
    assert.deepEqual(await sweepErased(second.root), [caseId])
    assert.equal(existsSync(join(second.root, casePathsOf(caseId).real)), false)
  } finally {
    second.drop()
  }
  const untouched = await laptop()
  try {
    pullRecord(untouched.root, { case_id_digests: [caseIdDigest(otherId)], case_fingerprints: [] })
    writeFileSync(join(untouched.root, '.baori/cases/notes.yaml'), 'x')
    writeFileSync(join(untouched.root, '.baori/cases/readme.md'), 'x')
    assert.deepEqual(await sweepErased(untouched.root), [])
    assert.equal(existsSync(join(untouched.root, casePathsOf(caseId).real)), true)
  } finally {
    untouched.drop()
  }
})

void test('the erased record keeps ids and fingerprints once, sorted, and ignores what is not one', async () => {
  const root = projectFolder()
  try {
    assert.deepEqual(await readErased(root), { case_id_digests: [], case_fingerprints: [] })
    assert.deepEqual(await sweepErased(root), [])
    const print = `sha256:${'0f'.repeat(32)}`
    await recordErased(root, { case_ids: [otherId, caseId, 'ana@example.com'] })
    await recordErased(root, { case_ids: [caseId], case_fingerprints: [print, 'nope'] })
    assert.deepEqual(await readErased(root), {
      case_id_digests: [caseIdDigest(caseId), caseIdDigest(otherId)].sort(),
      case_fingerprints: [print],
    })
    pullRecord(root, { case_id_digests: 'x' })
    assert.deepEqual(await readErased(root), { case_id_digests: [], case_fingerprints: [] })
    pullRecord(root, [])
    assert.deepEqual(await readErased(root), { case_id_digests: [], case_fingerprints: [] })
    assert.deepEqual(await sweepErased(root), [])
    pullRecord(root, { case_id_digests: [caseIdDigest(caseId)] })
    assert.deepEqual(await sweepErased(root), [])
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})
