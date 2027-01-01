import assert from 'node:assert/strict'
import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, test } from 'node:test'

import type { ToolDeps } from '../src/tools.ts'
import { call, fixedNow, project, removeProjects, session, toolDeps } from './tools/tool-support.ts'

/*
 * case_save over the real protocol: the name of the client comes from initialize and the session id from _meta, both
 * written by the host, and the arguments are what the AI writes. The marks are a stand-in for ~/.baori.
 */
const sessionId = '0199-the-session-of-the-host'
const codex = 'codex-mcp-client'
const minute = 60_000
const madeUp = /^This host cannot scrub your words/u
const body =
  'agent: refund\nsummary: A made-up customer wants a refund.\ninput:\n  order: made-up\nexpected:\n  outcome: It waits.\n'
after(removeProjects)

type Marks = NonNullable<ToolDeps['seams']['marks']>

/** Marks that hold one session, read so many minutes ago. */
const marksAt = (minutes: number, of = sessionId): Marks => ({
  readAt: (id) => (id === of ? new Date(fixedNow.getTime() - minutes * minute) : undefined),
  renew: () => undefined,
})

interface Save {
  readonly client?: string | undefined
  readonly meta?: unknown
  readonly args?: Readonly<Record<string, unknown>>
  readonly seams?: Partial<ToolDeps['seams']>
  readonly text?: string
}

/** One session of a host that saves one case: what the tool printed, and the cases that were saved. */
async function save(given: Save) {
  const { client = codex, args, seams, text = body } = given
  const meta = 'meta' in given ? given.meta : { sessionId }
  const root = project()
  writeFileSync(join(root, 'c.yaml'), text)
  const deps = toolDeps(root)
  const open = { marks: marksAt(1), switches: { codex: true, claude: true } }
  const params = { name: 'case_save', arguments: { file: 'c.yaml', ...args }, _meta: meta }
  const frames = await session({ ...deps, seams: { ...deps.seams, ...open, ...seams } }, [
    call(1, 'initialize', { protocolVersion: '2025-11-25', clientInfo: { name: client } }),
    call(2, 'tools/call', params),
  ])
  const result = frames[1]?.result?.structuredContent as Record<string, unknown>
  const folder = join(root, '.baori/cases')
  const cases = existsSync(folder) ? readdirSync(folder) : []
  return {
    code: result.exit_code,
    refusal: result.code,
    err: result.err as string[],
    cases: cases.map((name) => readFileSync(join(folder, name), 'utf8')),
  }
}

/** Checks that a save was refused with one sentence and left no case. */
async function refused(given: Save, sentence: RegExp): Promise<void> {
  const { code, err, cases } = await save(given)
  assert.deepEqual([code, cases], [1, []])
  assert.equal(err.length, 1)
  assert.match(err[0] ?? '', sentence)
}

for (const [criterion, client, host] of [
  ['AC-103', codex, 'codex'],
  ['AC-111', 'claude-code', 'claude'],
] as const)
  void test(`${criterion}: with the switch of ${host} open, a real case with a fresh mark for the session the host sent is saved`, async () => {
    const { code, err, cases } = await save({ client })
    assert.deepEqual([code, err, cases.length], [0, [], 1])
    assert.match(cases[0] ?? '', new RegExp(`\\n {2}host: ${host}\\n$`, 'u'))
    assert.ok(!(cases[0] ?? '').includes(sessionId))
  })

for (const client of [codex, 'claude-code'])
  void test(`AC-102 AC-111: ${client} is refused without a session id or a fresh mark, also when the host argument says claude`, async () => {
    for (const args of [{}, { host: 'claude' }]) {
      for (const meta of [undefined, {}, { sessionId: '' }, { sessionId: 7 }, 'text', null])
        await refused({ client, meta, args }, /^This AI tool did not say which session/u)
      for (const marks of [
        { ...marksAt(1), readAt: () => undefined },
        marksAt(1, 'another session'),
        marksAt(-1),
      ])
        await refused(
          { client, args, seams: { marks } },
          /^Baori has no proof that its scrub hook ran/u,
        )
      await refused({ client, args, seams: { marks: marksAt(60) } }, /more than an hour ago/u)
    }
  })

void test('AC-105: the host argument does not choose the rule, and no argument or case file gives a session id', async () => {
  const onlyClaude = { switches: { codex: false, claude: true } }
  await refused({ args: { host: 'claude' }, seams: onlyClaude }, madeUp)
  const none = { meta: undefined }
  const noSession = /^This AI tool did not say which session/u
  await refused({ ...none, args: { host: 'claude' } }, noSession)
  await refused({ ...none, text: `${body}session_id: ${sessionId}\n` }, noSession)
  for (const field of ['session_id', 'sessionId', '_meta', 'caller', 'client']) {
    const { refusal, cases } = await save({ ...none, args: { [field]: sessionId } })
    assert.deepEqual([refusal, cases], ['input_invalid', []], field)
  }
})

void test('AC-105: a session id is used for its own call only', async () => {
  const root = project()
  writeFileSync(join(root, 'c.yaml'), body)
  const given = toolDeps(root)
  const seams = { ...given.seams, marks: marksAt(1), switches: { codex: true, claude: true } }
  const params = { name: 'case_save', arguments: { file: 'c.yaml' } }
  const frames = await session({ ...given, seams }, [
    call(1, 'initialize', { clientInfo: { name: codex } }),
    call(2, 'tools/call', { ...params, _meta: { sessionId } }),
    call(3, 'tools/call', params),
  ])
  const codes = frames.slice(1).map((frame) => {
    const content = frame.result?.structuredContent as Record<string, unknown>
    return content.exit_code
  })
  assert.deepEqual(codes, [0, 1])
})

void test('AC-114 AC-148: with the switches as they are shipped, a real case with a fresh mark is refused and a made-up one is asked for', async () => {
  for (const client of [codex, 'claude-code'])
    for (const args of [{}, { host: 'claude' }, { host: 'codex' }])
      await refused({ client, args, seams: { switches: undefined } }, madeUp)
})

void test('AC-107: a client Baori does not know, or that gives no name, saves no real case', async () => {
  for (const client of ['gemini-cli-mcp-client', 'some-editor', ''])
    await refused({ client, args: { host: 'claude' } }, madeUp)
  const root = project()
  writeFileSync(join(root, 'c.yaml'), body)
  const params = { name: 'case_save', arguments: { file: 'c.yaml' }, _meta: { sessionId } }
  const given = toolDeps(root)
  const seams = { ...given.seams, marks: marksAt(1), switches: { codex: true, claude: true } }
  const [frame] = await session({ ...given, seams }, [call(1, 'tools/call', params)])
  const said = frame?.result?.structuredContent as { err: string[] }
  assert.match(said.err[0] ?? '', madeUp)
})
