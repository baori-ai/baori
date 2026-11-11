import assert from 'node:assert/strict'
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkRecorded, type RecordedAnswers } from '@baori/contract'

import {
  answersFile,
  answersPath,
  answersText,
  readAnswers,
  recordedCall,
  withAnswer,
  writeAnswers,
  type Recording,
} from '../src/connectors/recorded.js'
import { digestOf } from '../src/connectors/tool-hash.js'
import { refuses } from './__fixtures__/compile.js'
import { within } from './config-support.js'

const hash = `sha256:${'a'.repeat(64)}`
const changed = `sha256:${'b'.repeat(64)}`
const late = {
  tool: 'search-issues',
  hash,
  input: { query: 'late parcel' },
  answer: { issues: [] },
}
const later = (run: () => unknown): Promise<unknown> => Promise.resolve().then(run)

function recorded(first: Recording, ...rest: Recording[]): RecordedAnswers {
  let answers = withAnswer('tracker', undefined, first)
  for (const call of rest) answers = withAnswer('tracker', answers, call)
  return answers
}

void test('the answers of a connection sit beside its pin, in the committed folder', () => {
  assert.equal(answersFile('tracker'), '.baori/pinned/tracker.answers.json')
  assert.equal(answersPath('/project', 'tracker'), '/project/.baori/pinned/tracker.answers.json')
  assert.throws(() => answersPath('/project', '../keys'), { code: 'connector-bad-pin-name' })
})

void test('a recorded call is kept with the digest of its input and passes the contract', () => {
  const answers = withAnswer('tracker', undefined, late)
  assert.deepEqual(checkRecorded(answers), { ok: true, value: answers })
  assert.deepEqual(answers.calls, [{ ...late, digest: digestOf({ query: 'late parcel' }) }])
})

void test('AC-25: recording the same call again replaces its answer and adds no second one', () => {
  const first = withAnswer('tracker', undefined, late)
  const again = withAnswer('tracker', first, { ...late, answer: { issues: ['ISSUE-7'] } })
  assert.equal(again.calls.length, 1)
  assert.deepEqual(again.calls[0]?.answer, { issues: ['ISSUE-7'] })
  const reordered = withAnswer('tracker', again, { ...late, input: { query: 'late parcel' } })
  assert.equal(reordered.calls.length, 1)
})

void test('calls stay sorted by tool and then by digest, so the file is the same every time', () => {
  const other = { ...late, input: { query: 'broken box' } }
  const made = { tool: 'create-issue', hash, input: { title: 'x' }, answer: { text: 'ok' } }
  const one = recorded(late, other, made)
  const two = recorded(made, other, late)
  assert.equal(answersText(one), answersText(two))
  assert.deepEqual(
    one.calls.map(({ tool }) => tool),
    ['create-issue', 'search-issues', 'search-issues'],
  )
  const [, first, second] = one.calls
  assert.ok(first !== undefined && second !== undefined && first.digest < second.digest)
})

void test('AC-24: only the same tool, the same input and the same hash find a recorded answer', () => {
  const answers = withAnswer('tracker', undefined, late)
  const asked = { tool: 'search-issues', hash, input: { query: 'late parcel' } }
  assert.deepEqual(recordedCall(answers, asked)?.answer, { issues: [] })
  assert.equal(recordedCall(answers, { ...asked, input: { query: 'other' } }), undefined)
  assert.equal(recordedCall(answers, { ...asked, hash: changed }), undefined)
  assert.equal(recordedCall(answers, { ...asked, tool: 'create-issue' }), undefined)
  assert.equal(recordedCall(undefined, asked), undefined)
  const empty = withAnswer('tracker', undefined, { ...late, input: {} })
  assert.deepEqual(recordedCall(empty, { ...asked, input: undefined })?.answer, { issues: [] })
})

void test('answers are written whole and read back, and no file means none recorded', () =>
  within({}, async (root) => {
    await Promise.resolve()
    assert.equal(readAnswers(root, 'tracker'), undefined)
    const answers = withAnswer('tracker', undefined, late)
    assert.equal(writeAnswers(root, answers), '.baori/pinned/tracker.answers.json')
    assert.equal(readFileSync(answersPath(root, 'tracker'), 'utf8'), answersText(answers))
    assert.deepEqual(readAnswers(root, 'tracker'), answers)
    assert.equal(existsSync(join(root, '.baori/pinned/tracker.json')), false)
  }))

void test('an answers file that is broken, of another shape or of another connection is refused', () =>
  within({ '.baori/pinned/tracker.answers.json': '{' }, async (root) => {
    const texts = ['{', '{ "format": 9 }', answersText(withAnswer('desk', undefined, late))]
    for (const text of texts) {
      writeFileSync(answersPath(root, 'tracker'), text)
      const message = await refuses(
        later(() => readAnswers(root, 'tracker')),
        'connector-answers-unreadable',
      )
      assert.equal(
        message,
        '.baori/pinned/tracker.answers.json, the recorded answers of connection tracker, ' +
          'cannot be read. Restore it from git, or delete it and record the calls again with ' +
          'baori connections:record.',
      )
    }
  }))
