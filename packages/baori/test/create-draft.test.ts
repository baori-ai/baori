// @obligation AC-28
import assert from 'node:assert/strict'
import { existsSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { createCommand, createFlagsOf, createSeams } from '../src/cli/create/create-command.js'
import { readDraftFile } from '../src/create/draft.js'
import { CreateRefusal } from '../src/create/errors.js'
import { keep } from './cli-support.js'
import { draft, draftFile, scratch, seams, tree } from './create/create-support.js'

const refusedWith = (code: string, said: RegExp) => (error: unknown) => {
  assert.ok(error instanceof CreateRefusal)
  assert.equal(error.code, code)
  assert.match(error.message, said)
  return true
}

void test('AC-28: create refuses a run with no draft description and says how to get one', async () => {
  const dir = scratch()
  try {
    await assert.rejects(
      createCommand(createFlagsOf([]), keep(dir.root), seams()),
      refusedWith('create_draft_missing', /baori create --draft <file>/),
    )
    assert.deepEqual(tree(dir.root), {})
  } finally {
    dir.drop()
  }
})

void test('AC-28: create refuses a draft file that does not exist', () => {
  assert.throws(
    () => readDraftFile('/nowhere/draft.json'),
    refusedWith('create_draft_missing', /no draft description at \/nowhere\/draft\.json/),
  )
})

void test('AC-28: create refuses a draft file that is not JSON', () => {
  const dir = scratch()
  try {
    const file = join(dir.root, 'draft.json')
    writeFileSync(file, '{ not json')
    assert.throws(() => readDraftFile(file), refusedWith('create_draft_invalid', /not JSON/))
  } finally {
    dir.drop()
  }
})

void test('AC-28: create refuses a draft that breaks draft.json and names the field', () => {
  const dir = scratch()
  try {
    const file = draftFile(dir.root, { ...draft, steps: [] })
    assert.throws(() => readDraftFile(file), refusedWith('create_draft_invalid', /\/steps/))
  } finally {
    dir.drop()
  }
})

void test('AC-28: create refuses two step ids that would give one class file', () => {
  const dir = scratch()
  try {
    const steps = [
      { id: 'find_order', title: 'Find', kind: 'tool' },
      { id: 'find-order', title: 'Find again', kind: 'tool' },
    ]
    const file = draftFile(dir.root, { ...draft, steps })
    assert.throws(
      () => readDraftFile(file),
      refusedWith('create_draft_invalid', /find_order and find-order give the same class name/),
    )
  } finally {
    dir.drop()
  }
})

void test('AC-28: a draft with no connections writes an empty connections file', async () => {
  const dir = scratch()
  try {
    const io = keep(dir.root)
    const file = draftFile(join(dir.root, 'in'), { ...draft, connections: [], never: [] })
    assert.equal(await createCommand(createFlagsOf(['--draft', file]), io, seams()), 0)
    const files = tree(dir.root)
    assert.match(String(files['agents/config/connections.ts']), /defineConnections\(\{\}\)/)
    assert.match(
      String(files['agents/app/refund-helper/agents/refund-helper/agent.yaml']),
      /^never: \[\]$/m,
    )
    assert.match(String(io.lines[1]), /^Next: cd agents,/)
  } finally {
    dir.drop()
  }
})

void test('AC-28: the limit is written in the currency units of its own currency', async () => {
  const dir = scratch()
  try {
    const file = draftFile(join(dir.root, 'in'), {
      ...draft,
      limit: { amount_minor: 500, currency: 'JPY' },
    })
    await createCommand(createFlagsOf(['--draft', file]), keep(dir.root), seams())
    const yaml = String(tree(dir.root)['agents/app/refund-helper/agents/refund-helper/agent.yaml'])
    assert.match(yaml, /money: \{ amount: 500, currency: JPY \}/)
  } finally {
    dir.drop()
  }
})

void test('AC-28: create takes one folder and only --draft', () => {
  assert.throws(() => createFlagsOf(['a', 'b']), /baori create takes one folder/)
  assert.throws(() => createFlagsOf(['--force']), /baori create takes a folder and --draft <file>/)
  assert.deepEqual(createFlagsOf(['x', '--draft', 'd.json']), { folder: 'x', draft: 'd.json' })
})

void test('AC-28: a draft path that cannot be read is reported as it is', () => {
  const dir = scratch()
  try {
    assert.throws(() => readDraftFile(dir.root), /EISDIR/)
  } finally {
    dir.drop()
  }
})

void test('AC-28: the real create seams give a fresh temp folder and the real sandbox writer', async () => {
  const real = createSeams()
  const temp = await real.tempDir()
  try {
    assert.ok(existsSync(temp))
    assert.ok(real.clock() instanceof Date)
    assert.equal(typeof real.sandbox.check, 'function')
  } finally {
    rmSync(temp, { recursive: true, force: true })
  }
})
