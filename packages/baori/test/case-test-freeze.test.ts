import assert from 'node:assert/strict'
import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { loadAttacks } from '../src/case-test/attacks.js'
import { freezeCase, refuseIfFrozen, verifyFrozen } from '../src/case-test/freeze.js'
import { caseFingerprint, casePathsOf, frozenPath } from '../src/seams/case.js'
import { caseId, caseText, projectWithCase } from './egret/case-test-support.js'

const clock = (): Date => new Date('2026-11-26T10:00:00.123Z')

async function frozen() {
  const project = projectWithCase()
  const library = await loadAttacks({ clock })
  const fingerprint = await freezeCase({ root: project.root, id: caseId, library, clock })
  return { ...project, library, fingerprint }
}

// @obligation AC-16 AC-67
void test('AC-16 AC-67: freezing writes the case test with the fingerprint, the made-up path and the schema version', async () => {
  const project = await frozen()
  try {
    assert.equal(project.fingerprint, caseFingerprint(caseText))
    const test = JSON.parse(
      readFileSync(join(project.root, casePathsOf(caseId).caseTest), 'utf8'),
    ) as Record<string, unknown>
    assert.equal(test.fingerprint, project.fingerprint)
    assert.equal(test.made_up, casePathsOf(caseId).madeUp)
    assert.equal(test.frozen_at, '2026-11-26T10:00:00Z')
    assert.equal(test.case_schema_version, '1.0.0')
    assert.equal((test.attack_fixtures as unknown[]).length, project.library.fixtures.length)
    const record = JSON.parse(readFileSync(join(project.root, frozenPath), 'utf8')) as {
      cases: Record<string, unknown>
    }
    assert.ok(caseId in record.cases)
  } finally {
    project.drop()
  }
})

// @obligation AC-15
void test('AC-15: an edit to the real case is refused with case-frozen by the check and by the save guard', async () => {
  const project = await frozen()
  try {
    await assert.rejects(refuseIfFrozen(project.root, caseId), { code: 'case-frozen' })
    writeFileSync(join(project.root, casePathsOf(caseId).real), `${caseText}# edited\n`)
    await assert.rejects(verifyFrozen(project.root, caseId), { code: 'case-frozen' })
  } finally {
    project.drop()
  }
})

// @obligation AC-15
void test('AC-15: an edit to the case test is refused with case-frozen', async () => {
  const project = await frozen()
  try {
    const file = join(project.root, casePathsOf(caseId).caseTest)
    writeFileSync(file, `${readFileSync(file, 'utf8')} `)
    await assert.rejects(verifyFrozen(project.root, caseId), { code: 'case-frozen' })
  } finally {
    project.drop()
  }
})

// @obligation AC-15
void test('AC-15: a second freeze over another fingerprint is refused with freeze-other-fingerprint, over the same one it is a no-op', async () => {
  const project = await frozen()
  try {
    assert.equal(
      await freezeCase({ root: project.root, id: caseId, library: project.library, clock }),
      project.fingerprint,
    )
    writeFileSync(join(project.root, casePathsOf(caseId).real), `${caseText}# edited\n`)
    await assert.rejects(
      freezeCase({ root: project.root, id: caseId, library: project.library, clock }),
      { code: 'freeze-other-fingerprint' },
    )
  } finally {
    project.drop()
  }
})

// @obligation AC-15
void test('AC-15: a case with no real case or no made-up copy cannot be frozen, and a case never frozen is not found', async () => {
  const project = projectWithCase(false)
  try {
    const library = await loadAttacks({ clock })
    await assert.rejects(freezeCase({ root: project.root, id: caseId, library, clock }), {
      code: 'case-not-found',
    })
    await assert.rejects(verifyFrozen(project.root, caseId), { code: 'case-not-found' })
    await refuseIfFrozen(project.root, caseId)
  } finally {
    project.drop()
  }
})

// @obligation AC-67
void test('AC-67: the committed case-test fixture of each schema version validates, so a bump shows in the frozen test', async () => {
  const { checkCaseTest } = await import('@baori/contract')
  const project = await frozen()
  try {
    const written = JSON.parse(
      readFileSync(join(project.root, casePathsOf(caseId).caseTest), 'utf8'),
    ) as object
    assert.equal(checkCaseTest(written).ok, true)
    assert.equal(checkCaseTest({ ...written, case_schema_version: '2.0.0' }).ok, true)
    assert.equal(checkCaseTest({ ...written, case_schema_version: 'two' }).ok, false)
  } finally {
    project.drop()
  }
})

// @obligation AC-15
void test('AC-15: a case that is not one YAML mapping is refused with case-yaml-unsafe, and an unreadable file is not hidden', async () => {
  const { caseValueOf } = await import('../src/case-test/freeze.js')
  assert.throws(() => caseValueOf('- one\n- two\n'), { code: 'case-yaml-unsafe' })
  assert.throws(() => caseValueOf('a: [unclosed'), { code: 'case-yaml-unsafe' })
  const project = projectWithCase()
  try {
    const { mkdirSync, rmSync } = await import('node:fs')
    const real = join(project.root, casePathsOf(caseId).real)
    rmSync(real)
    mkdirSync(real)
    const library = await loadAttacks({ clock })
    await assert.rejects(freezeCase({ root: project.root, id: caseId, library, clock }), {
      code: 'EISDIR',
    })
  } finally {
    project.drop()
  }
})

// @obligation AC-15
// @obligation AC-12
void test('AC-15 AC-12: the made-up copy is fingerprinted at the freeze, and an edit to it is refused on a fresh clone too', async () => {
  const project = await frozen()
  try {
    const record = JSON.parse(readFileSync(join(project.root, frozenPath), 'utf8')) as {
      cases: Record<string, { made_up: string }>
    }
    assert.equal(record.cases[caseId]?.made_up, caseFingerprint(caseText))
    const { rmSync } = await import('node:fs')
    rmSync(join(project.root, casePathsOf(caseId).real))
    assert.equal((await verifyFrozen(project.root, caseId)).real, undefined)
    const madeUp = join(project.root, casePathsOf(caseId).madeUp)
    writeFileSync(madeUp, caseText.replace('made-up-order', 'another-order'))
    await assert.rejects(verifyFrozen(project.root, caseId), { code: 'case-frozen' })
    rmSync(madeUp)
    await assert.rejects(verifyFrozen(project.root, caseId), { code: 'case-frozen' })
  } finally {
    project.drop()
  }
})

// @obligation AC-15
// @obligation AC-64
void test('AC-15 AC-64: a made-up copy with a tag is refused by the safe reader before it is frozen', async () => {
  const project = projectWithCase()
  try {
    writeFileSync(
      join(project.root, casePathsOf(caseId).madeUp),
      `${caseText}note: !!binary aGVsbG8=\n`,
    )
    const library = await loadAttacks({ clock })
    await assert.rejects(freezeCase({ root: project.root, id: caseId, library, clock }), {
      code: 'case-yaml-unsafe',
    })
  } finally {
    project.drop()
  }
})
