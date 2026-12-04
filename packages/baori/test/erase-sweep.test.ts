import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import {
  copyFileSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { test } from 'node:test'

import {
  caseIdDigest,
  erasedPath,
  readErased,
  recordErased,
  sweepErased,
} from '../src/erase/index.js'
import { casePathsOf } from '../src/seams/case.js'
import { projectFolder } from './egret/case-support.js'
import { caseId, seedCase } from './erase/erase-support.js'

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

const hookSource = resolve(import.meta.dirname, '../../../plugins/baori/hooks/erase-sweep.mjs')

const runThroughLink = (
  withRuntime: boolean,
): { status: number | null; out: string; err: string } => {
  const base = mkdtempSync(join(tmpdir(), 'erase-hook-'))
  try {
    mkdirSync(join(base, 'real/hooks'), { recursive: true })
    copyFileSync(hookSource, join(base, 'real/hooks/erase-sweep.mjs'))
    if (withRuntime) {
      mkdirSync(join(base, 'real/runtime/baori/dist/erase'), { recursive: true })
      writeFileSync(
        join(base, 'real/runtime/baori/dist/erase/sweep.js'),
        'export const sweepErased = () => Promise.resolve(["C-1", "C-2"])\n',
      )
      writeFileSync(join(base, 'real/runtime/baori/package.json'), '{"type":"module"}')
    }
    symlinkSync(join(base, 'real'), join(base, 'link'))
    const run = spawnSync(process.execPath, [join(base, 'link/hooks/erase-sweep.mjs')], {
      cwd: base,
      encoding: 'utf8',
    })
    return { status: run.status, out: run.stdout, err: run.stderr }
  } finally {
    rmSync(base, { recursive: true, force: true })
  }
}

// @obligation AC-1601
void test('AC-1601: the erase sweep hook run through a symlinked path runs the sweep and exits 0', () => {
  const ran = runThroughLink(true)
  assert.equal(ran.status, 0)
  assert.equal(ran.out, 'Baori removed 2 erased case(s) from this laptop.\n')
})

// @obligation AC-1601
void test('AC-1601: through a symlink with no runtime the hook says the erase sweep did not run and exits 0', () => {
  const ran = runThroughLink(false)
  assert.equal(ran.status, 0)
  assert.match(ran.err, /The erase sweep did not run/u)
})
