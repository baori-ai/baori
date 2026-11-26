import assert from 'node:assert/strict'
import { existsSync, mkdirSync, readFileSync, statSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { createCaseFiles } from '../src/case/case-store.js'
import { fingerprintLine, fingerprintLinesIn } from '../src/case/fingerprint-line.js'
import { newCaseId } from '../src/case/new-id.js'
import { casePathsOf, caseFingerprint } from '../src/seams/case.js'
import { caseId, codeOf, emailScanner, madeUpCase, projectFolder } from './egret/case-support.js'

const realPath = (root: string): string => join(root, casePathsOf(caseId).real)

// @obligation AC-11
void test('saveCase refuses a summary holding an email with case-scan-failed and writes no file (AC-11)', async () => {
  const root = projectFolder()
  const files = createCaseFiles({ root, scanner: emailScanner })
  const bad = madeUpCase('Mail me at someone@example.com about the broken kettle.')
  let sentence = ''
  try {
    await files.save(bad, 'real')
  } catch (error) {
    sentence = (error as Error).message
  }
  assert.match(sentence, /1 email/u)
  assert.equal(sentence.includes('someone@example.com'), false)
  assert.equal(existsSync(realPath(root)), false)
  assert.equal(await codeOf(() => files.save(bad, 'made-up')), 'case-scan-failed')
  assert.equal(existsSync(join(root, casePathsOf(caseId).madeUp)), false)
})

// @obligation AC-11
void test('saveCase refuses an email hidden in the input or the expected outcome (AC-11)', async () => {
  const root = projectFolder()
  const files = createCaseFiles({ root, scanner: emailScanner })
  const inInput = { ...madeUpCase(), input: { note: 'a@b.example' } }
  const inOutcome = { ...madeUpCase(), expected: { outcome: 'Tell a@b.example it is done.' } }
  assert.equal(await codeOf(() => files.save(inInput, 'real')), 'case-scan-failed')
  assert.equal(await codeOf(() => files.save(inOutcome, 'real')), 'case-scan-failed')
})

// @obligation AC-11
void test('saveCase saves a clean case that readCase reads back, as a private file (AC-11)', async () => {
  const root = projectFolder()
  const files = createCaseFiles({ root, scanner: emailScanner })
  await files.save(madeUpCase(), 'real')
  assert.deepEqual(await files.read(caseId, 'real'), madeUpCase())
  assert.equal(statSync(realPath(root)).mode & 0o077, 0)
})

// @obligation AC-11
void test('saveCase refuses a case that does not match the case schema (AC-11)', async () => {
  const files = createCaseFiles({ root: projectFolder(), scanner: emailScanner })
  const broken = { ...madeUpCase(), summary: '' }
  assert.equal(await codeOf(() => files.save(broken, 'real')), 'case-yaml-unsafe')
})

// @obligation AC-11
void test('saveCase refuses a case that the freeze record names and readCase says when a case is missing (AC-11)', async () => {
  const root = projectFolder()
  const files = createCaseFiles({ root, scanner: emailScanner })
  const digest = `sha256:${'a'.repeat(64)}`
  mkdirSync(join(root, '.baori'))
  writeFileSync(
    join(root, '.baori', 'frozen.json'),
    JSON.stringify({
      cases: { [caseId]: { fingerprint: digest, case_test: digest, made_up: digest } },
    }),
  )
  assert.equal(await codeOf(() => files.save(madeUpCase(), 'real')), 'case-frozen')
  assert.equal(await codeOf(() => files.read(caseId, 'made-up')), 'case-not-found')
})

// @obligation AC-11
void test('the made-up copy carries the fingerprint line of the real case (AC-11)', async () => {
  const root = projectFolder()
  const files = createCaseFiles({ root, scanner: emailScanner })
  await files.save(madeUpCase(), 'real')
  await files.save(madeUpCase('Another made-up customer wants a refund.'), 'made-up')
  const real = readFileSync(realPath(root), 'utf8')
  const copy = readFileSync(join(root, casePathsOf(caseId).madeUp), 'utf8')
  assert.deepEqual(fingerprintLinesIn(copy), [{ id: caseId, fingerprint: caseFingerprint(real) }])
  assert.equal(copy.includes(fingerprintLine(caseId, real)), true)
  assert.equal((await files.read(caseId, 'made-up')).id, caseId)
})

// @obligation AC-11
void test('a made-up copy saved with no real case has no fingerprint line, and new ids are valid (AC-11)', async () => {
  const root = projectFolder()
  const files = createCaseFiles({ root, scanner: emailScanner })
  await files.save(madeUpCase(), 'made-up')
  assert.deepEqual(
    fingerprintLinesIn(readFileSync(join(root, casePathsOf(caseId).madeUp), 'utf8')),
    [],
  )
  const id = newCaseId(new Date('2026-11-26T10:00:00Z'))
  assert.equal(casePathsOf(id).real, `.baori/cases/${id}.yaml`)
})
