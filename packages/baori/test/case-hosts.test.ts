import assert from 'node:assert/strict'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import {
  caseAddCommand,
  caseAddFlagsOf,
  caseSaveSentence,
  type CaseAddSeams,
} from '../src/cli/case/case-add-command.js'
import { madeUpCaseSentence } from '../src/case/hosts.js'
import type { BuildError } from '../src/errors/BuildError.js'
import { casePathsOf } from '../src/seams/case.js'
import { caseId, emailScanner, projectFolder } from './egret/case-support.js'
import { provenSeams } from './egret/proof-support.js'

const clock = (): Date => new Date('2026-11-26T10:00:00Z')
const body =
  'agent: refund\nsummary: A made-up customer wants a refund.\ninput:\n  order: made-up\nexpected:\n  outcome: It waits.\n'

/** Runs case:add as a terminal does, or with what a host says beside a call of case_save. */
const run = async (root: string, args: string[], seams?: CaseAddSeams) => {
  const out: string[] = []
  const err: string[] = []
  const io = {
    cwd: root,
    out: (line: string) => out.push(line),
    err: (line: string) => err.push(line),
  }
  const code = await caseAddCommand(
    caseAddFlagsOf(args),
    io,
    seams ?? { scanner: emailScanner, clock },
  )
  return { code, out, err }
}

for (const [host, sentence] of [
  ['codex', caseSaveSentence],
  ['gemini', madeUpCaseSentence],
] as const) {
  // @obligation AC-14
  void test(`the ${host} host gets a sentence that offers a made-up case and no real case is saved (AC-14)`, async () => {
    const root = projectFolder()
    writeFileSync(join(root, 'c.yaml'), body)
    const result = await run(root, ['c.yaml', '--host', host])
    assert.equal(result.code, 1)
    assert.deepEqual(result.err, [sentence])
    assert.equal(existsSync(join(root, '.baori', 'cases')), false)
  })
}

// @obligation AC-14
void test('the codex host may still save a made-up copy (AC-14)', async () => {
  const root = projectFolder()
  writeFileSync(join(root, 'c.yaml'), body)
  const result = await run(root, ['c.yaml', '--host', 'codex', '--made-up-of', caseId])
  assert.equal(result.code, 0)
  assert.equal(existsSync(join(root, casePathsOf(caseId).madeUp)), true)
})

// @obligation AC-14
void test('case:add saves a real case, keeps it out of git and prints no case text (AC-14)', async () => {
  const root = projectFolder()
  writeFileSync(join(root, 'c.yaml'), body)
  const result = await run(root, ['c.yaml'], provenSeams(clock()))
  assert.equal(result.code, 0)
  assert.equal(result.out.join('\n').includes('made-up customer'), false)
  assert.match(readFileSync(join(root, '.gitignore'), 'utf8'), /^\.baori\/cases\/$/mu)
  await run(root, ['c.yaml'], provenSeams(clock()))
  assert.equal(readFileSync(join(root, '.gitignore'), 'utf8').match(/baori\/cases/gu)?.length, 1)
})

// @obligation AC-11
void test('case:add refuses an email in the file with case-scan-failed and saves nothing (AC-11)', async () => {
  const root = projectFolder()
  writeFileSync(join(root, 'c.yaml'), body.replace('made-up customer', 'someone@example.com'))
  await assert.rejects(
    run(root, ['c.yaml'], provenSeams(clock())),
    (error: BuildError) => error.code === 'case-scan-failed',
  )
  assert.equal(existsSync(join(root, '.baori', 'cases')), false)
})

// @obligation AC-14
void test('case:add refuses unknown flags, a second file, a missing file and an unknown host (AC-14)', () => {
  for (const args of [
    [],
    ['a', 'b'],
    ['a', '--wat'],
    ['a', '--host', 'vim'],
    ['a', '--made-up-of'],
  ])
    assert.throws(
      () => caseAddFlagsOf(args),
      (error: BuildError) => error.code === 'bad-flag',
    )
})

// @obligation AC-11
// @obligation AC-64
void test('case:add refuses a binary-tagged value that hides an email from the scan and saves nothing (AC-11, AC-64)', async () => {
  const root = projectFolder()
  const hidden = Buffer.from('anna@example.com +31 6 12345678').toString('base64')
  writeFileSync(
    join(root, 'c.yaml'),
    body.replace('order: made-up', `order: made-up\n  note: !!binary ${hidden}`),
  )
  await assert.rejects(
    run(root, ['c.yaml'], provenSeams(clock())),
    (error: BuildError) => error.code === 'case-yaml-unsafe',
  )
  assert.equal(existsSync(join(root, '.baori', 'cases')), false)
})

// @obligation AC-14
void test('case:add without --host refuses a real case with a sentence and saves a made-up copy (AC-14)', async () => {
  const root = projectFolder()
  writeFileSync(join(root, 'c.yaml'), body)
  const result = await run(root, ['c.yaml'])
  assert.equal(result.code, 1)
  assert.deepEqual(result.err, [caseSaveSentence])
  assert.equal(existsSync(join(root, '.baori', 'cases')), false)
  const copy = await run(root, ['c.yaml', '--made-up-of', caseId])
  assert.equal(copy.code, 0)
})
