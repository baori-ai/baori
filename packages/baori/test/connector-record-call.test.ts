import assert from 'node:assert/strict'
import { existsSync, readFileSync } from 'node:fs'
import { PassThrough } from 'node:stream'
import { test } from 'node:test'

import { terminalConfirm } from '../src/cli/connections/confirm.js'
import { runConfig } from '../src/compile/config/run-config.js'
import type { McpResult } from '../src/connectors/mcp/guard-mcp.js'
import { answerOf, textOf, withoutKeys } from '../src/connectors/record/clean.js'
import { recordCall, type Recorder } from '../src/connectors/record/record.js'
import { answersPath } from '../src/connectors/recorded.js'
import { refuses } from './__fixtures__/compile.js'
import { recording } from './connectors/record-support.js'

const late = { connection: 'tracker', tool: 'search-issues', input: '{"query":"late parcel"}' }

interface Bench {
  readonly root: string
  readonly said: string[]
  readonly run: (result: McpResult, more?: Partial<Recorder>) => Recorder
}

async function within(body: (bench: Bench) => Promise<void>): Promise<void> {
  const project = await recording()
  try {
    const { connections } = await runConfig(project.root)
    const said: string[] = []
    const say = (line: string): number => said.push(line)
    const run = (result: McpResult, more: Partial<Recorder> = {}): Recorder => ({
      ...{ root: project.root, connections, environment: {}, say },
      call: () => Promise.resolve(result),
      ...more,
    })
    await body({ root: project.root, said, run })
  } finally {
    project.drop()
  }
}

void test('AC-27: what will be saved and the warning that the file is committed come before the write', () =>
  within(async ({ root, said, run }) => {
    const file = answersPath(root, 'tracker')
    const written: boolean[] = []
    const say = (line: string): void => {
      said.push(line)
      written.push(existsSync(file))
    }
    const stored = await recordCall(
      run({ structuredContent: { issues: ['ISSUE-7'] } }, { say }),
      late,
    )
    assert.equal(stored, true)
    assert.equal(
      said[0],
      'This call and its answer will be saved in .baori/pinned/tracker.answers.json:',
    )
    assert.deepEqual(JSON.parse(said[1] ?? ''), {
      tool: 'search-issues',
      input: { query: 'late parcel' },
      answer: { issues: ['ISSUE-7'] },
    })
    assert.equal(
      said[2],
      '.baori/pinned/tracker.answers.json is committed with the project, so everyone who can ' +
        'read the project can read this answer. Record against a test account, and delete what ' +
        'is private before you commit.',
    )
    assert.deepEqual(written, [false, false, false, true])
  }))

void test('AC-28: a key value the server echoes is taken out of the answer and named by its key only', () =>
  within(async ({ root, said, run }) => {
    const echoed = { structuredContent: { issues: ['Bearer fake-key', 'ISSUE-7'] } }
    await recordCall(run(echoed), late)
    const saved = readFileSync(answersPath(root, 'tracker'), 'utf8')
    assert.equal(saved.includes('fake-key'), false)
    assert.match(saved, /Bearer \[TRACKER_TOKEN removed\]/u)
    assert.equal(
      said[0],
      'The value of TRACKER_TOKEN was in the answer. It was removed and is not saved.',
    )
    assert.equal(said.join('\n').includes('fake-key'), false)
  }))

void test('an answer the server marks as an error is named in visible form and nothing is stored', () =>
  within(async ({ root, run }) => {
    const failed = { isError: true, content: [{ type: 'text', text: 'no \u001b[31mrights' }] }
    const message = await refuses(recordCall(run(failed), late), 'connector-record-failed')
    assert.equal(
      message,
      'The server answered the call of tracker/search-issues with an error, so nothing was ' +
        'recorded. In its own words, which are not trusted: "no \\u001b[31mrights". Fix the ' +
        'input and run it again.',
    )
    assert.equal(existsSync(answersPath(root, 'tracker')), false)
  }))

void test('AC-28, INV-1: a key value the server echoes in the words of its error is not in the sentence', () =>
  within(async ({ root, run }) => {
    const text = 'bad token Bearer fake-key'
    const failed = { isError: true, content: [{ type: 'text', text }] }
    const message = await refuses(recordCall(run(failed), late), 'connector-record-failed')
    assert.equal(message.includes('fake-key'), false)
    assert.match(message, /not trusted: "bad token Bearer \[TRACKER_TOKEN removed\]"\. Fix/u)
    assert.equal(existsSync(answersPath(root, 'tracker')), false)
  }))

void test('an answer that does not fit the pinned output is refused without its body', () =>
  within(async ({ root, run }) => {
    const odd = { structuredContent: { issues: 'body-marker' } }
    const message = await refuses(recordCall(run(odd), late), 'connector-record-answer-shape')
    assert.equal(message.includes('body-marker'), false)
    assert.match(message, /^The answer to the call of tracker\/search-issues does not fit/u)
    assert.equal(existsSync(answersPath(root, 'tracker')), false)
  }))

void test('an input that is not JSON, not an object or not what the tool takes is refused unsent', () =>
  within(async ({ run }) => {
    let calls = 0
    const counting = run({}, { call: () => Promise.resolve({ isError: (calls += 1) > 0 }) })
    for (const [input, why] of [
      ['{', 'it is not JSON'],
      ['[1]', 'it is not a JSON object'],
      ['null', 'it is not a JSON object'],
      ['{"query":7}', "the tool's input schema refuses it"],
    ] as const) {
      const message = await refuses(
        recordCall(counting, { ...late, input }),
        'connector-record-bad-input',
      )
      assert.ok(
        message.startsWith(`The --input given for tracker/search-issues cannot be sent: ${why}.`),
      )
    }
    assert.equal(calls, 0)
  }))

void test('the text of an answer is its text blocks joined, and key values leave every part of it', () => {
  const content = [{ type: 'text', text: 'one' }, { type: 'image' }, { type: 'text', text: 'two' }]
  assert.equal(textOf({ content }), 'one\ntwo')
  assert.equal(textOf({ content: 'none' }), '')
  assert.deepEqual(answerOf({ content }), { text: 'one\ntwo' })
  assert.deepEqual(answerOf({ structuredContent: { id: 1 }, content }), { id: 1 })
  const keys = { A_KEY: 'fake-"key"', B_KEY: 'fake-other', UNSET: '' }
  const cleaned = withoutKeys({ 'fake-"key"': ['x fake-"key" y'], n: 1 }, keys)
  assert.deepEqual(cleaned, {
    answer: { '[A_KEY removed]': ['x [A_KEY removed] y'], n: 1 },
    removed: ['A_KEY'],
  })
})

const everythingWritten = (stream: PassThrough): string => {
  const chunks: string[] = []
  stream.setEncoding('utf8')
  for (let chunk = stream.read() as unknown; typeof chunk === 'string'; chunk = stream.read()) {
    chunks.push(chunk)
  }
  return chunks.join('')
}

void test('a person at a terminal is asked once and only yes or y is a yes', async () => {
  assert.equal(terminalConfirm(new PassThrough(), new PassThrough()), undefined)
  const answers = ['yes\n', ' Y \n', 'no\n', '\n']
  const heard: boolean[] = []
  for (const typed of answers) {
    const input = Object.assign(new PassThrough(), { isTTY: true })
    const output = Object.assign(new PassThrough(), { isTTY: true })
    const confirm = terminalConfirm(input, output)
    assert.ok(confirm !== undefined)
    const asking = confirm('Send it once?')
    input.write(typed)
    heard.push(await asking)
    assert.match(everythingWritten(output), /Send it once\? Type yes to send it: /u)
  }
  assert.deepEqual(heard, [true, true, false, false])
})
