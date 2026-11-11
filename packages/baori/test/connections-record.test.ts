import assert from 'node:assert/strict'
import { test } from 'node:test'

import { digestOf } from '../src/connectors/tool-hash.js'
import { failing } from './connectors/support.js'
import {
  creating,
  found,
  recording,
  script,
  searching,
  type Recording,
} from './connectors/record-support.js'

async function within(body: (project: Recording) => Promise<void>, pinned = true): Promise<void> {
  const project = await recording(pinned)
  try {
    await body(project)
  } finally {
    project.drop()
  }
}

void test('AC-25: a successful call stores one answer, and the same call again replaces it', () =>
  within(async (project) => {
    const first = await project.record('none', ...searching)
    assert.equal(first.code, 0, first.err)
    assert.match(
      first.out,
      /tracker\/search-issues: recorded\. Commit \.baori\/pinned\/tracker\.answers\.json\.$/u,
    )
    const [call, ...rest] = project.answers()?.calls ?? []
    assert.deepEqual(rest, [])
    assert.deepEqual(
      [call?.tool, call?.input, call?.answer, call?.digest],
      [
        'search-issues',
        { query: 'late parcel' },
        { issues: ['ISSUE-7'] },
        digestOf({ query: 'late parcel' }),
      ],
    )
    const sent = project.fake.seen().at(-1)
    assert.deepEqual(
      [sent?.names, sent?.input],
      [['tracker', 'search_issues'], '{"query":"late parcel"}'],
    )
    const other = { ok: true, result: { structuredContent: { issues: ['ISSUE-9'] } } }
    project.fake.answers({ ...script, 'call tracker search_issues': other })
    const again = await project.record('none', ...searching)
    assert.equal(again.code, 0, again.err)
    assert.deepEqual(
      project.answers()?.calls.map(({ answer }) => answer),
      [{ issues: ['ISSUE-9'] }],
    )
    assert.equal(project.calls(), 2)
  }))

void test('AC-25: with no pin the command names it, sends nothing and writes nothing', () =>
  within(async (project) => {
    const { code, err } = await project.record('yes', ...searching)
    assert.equal(code, 1)
    assert.equal(
      err,
      'Connection tracker has no pinned tool list yet, so no call of it can be recorded. ' +
        'Set TRACKER_TOKEN in .env and run baori build first.',
    )
    assert.deepEqual([project.calls(), project.answers()], [0, undefined])
  }, false))

void test('AC-25: with no key the command names the key, sends nothing and writes nothing', () =>
  within(async (project) => {
    project.key('')
    const { code, err } = await project.record('yes', ...searching)
    assert.equal(code, 1)
    assert.match(
      err,
      /^The server of connection tracker was not asked, because its key is not set\./u,
    )
    assert.match(err, /connection tracker needs TRACKER_TOKEN/u)
    assert.deepEqual([project.calls(), project.answers()], [0, undefined])
  }))

void test('AC-25: an unreachable server is named and nothing is written', () =>
  within(async (project) => {
    project.fake.answers({ ...script, 'call tracker search_issues': failing('unreachable') })
    const { code, err } = await project.record('none', ...searching)
    assert.equal(code, 1)
    assert.match(err, /^The server of connection tracker could not be reached/u)
    assert.equal(project.answers(), undefined)
  }))

void test('AC-25: a tool the pin does not hold is named with the tools it holds, and nothing is sent', () =>
  within(async (project) => {
    const { code, err } = await project.record(
      'yes',
      'connections:record',
      'tracker',
      'close-issue',
    )
    assert.equal(code, 1)
    assert.equal(
      err,
      'The pinned tool list of connection tracker holds no tool named "close-issue", so nothing ' +
        'was sent. It holds create-issue, search-issues. Name one of them after ' +
        'the connection.',
    )
    assert.deepEqual([project.calls(), project.answers()], [0, undefined])
  }))

void test('AC-26: a tool not marked read is sent once after a yes and its text answer is stored', () =>
  within(async (project) => {
    const { code, err } = await project.record('yes', ...creating)
    assert.equal(code, 0, err)
    assert.deepEqual(project.asked, [
      'tracker/create-issue is not marked read, so this call may change something on the server ' +
        'of connection tracker. Send it once and record the answer?',
    ])
    assert.equal(project.calls(), 1)
    assert.deepEqual(project.answers()?.calls[0]?.answer, { text: 'Made ISSUE-8.' })
  }))

void test('AC-26: after a no the call is not sent and nothing is stored', () =>
  within(async (project) => {
    const { code, out } = await project.record('no', ...creating)
    assert.equal(code, 0)
    assert.equal(
      out,
      'tracker/create-issue: nothing was sent to the server and nothing was recorded.',
    )
    assert.deepEqual([project.asked.length, project.calls(), project.answers()], [1, 0, undefined])
  }))

void test('AC-26: with no terminal a tool not marked read is refused with a sentence and not sent', () =>
  within(async (project) => {
    const { code, err } = await project.record('none', ...creating)
    assert.equal(code, 1)
    assert.equal(
      err,
      'tracker/create-issue is not marked read, so recording it may change something on the ' +
        'server of connection tracker, and a person has to say yes at a terminal first. This ' +
        'command has no terminal, so nothing was sent. Run it yourself in a terminal; no flag ' +
        'skips the question.',
    )
    assert.deepEqual([project.calls(), project.answers()], [0, undefined])
  }))

void test('a tool marked read is recorded with no question', () =>
  within(async (project) => {
    await project.record('no', ...searching)
    assert.deepEqual([project.asked, project.calls()], [[], 1])
    assert.deepEqual(project.answers()?.calls[0]?.answer, found.result.structuredContent)
  }))

void test('a connection that is not mcp, a missing name and an unknown flag are sentences', () =>
  within(async (project) => {
    const other = await project.record('yes', 'connections:record', 'shop', 'x')
    assert.match(other.err, /^"shop" is not a connection with driver mcp/u)
    const usage = "Run baori connections:record <connection> <tool> --input '<json>'."
    for (const args of [['tracker'], ['tracker', 'a', 'b'], ['tracker', 'a', '--force']]) {
      const { code, err } = await project.record('yes', 'connections:record', ...args)
      assert.equal(code, 1)
      assert.ok(err.endsWith(usage), err)
    }
    const bare = await project.record('yes', 'connections:record', 'tracker', 'a', '--input')
    assert.match(bare.err, /^--input needs a value/u)
    assert.equal(project.calls(), 0)
  }))
