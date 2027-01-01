import assert from 'node:assert/strict'
import { existsSync, readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { parse } from 'yaml'

import { checkCaseFile } from '@baori/contract'

import { loadAttacks } from '../src/case-test/attacks.js'
import { freezeCase, verifyFrozen } from '../src/case-test/freeze.js'
import { createCaseFiles } from '../src/case/case-store.js'
import { hostOfClient, hostSwitches, madeUpCaseSentence } from '../src/case/hosts.js'
import {
  caseAddCommand,
  caseAddFlagsOf,
  caseSaveSentence,
  type CaseAddSeams,
} from '../src/cli/case/case-add-command.js'
import { eraseCommand, eraseFlagsOf } from '../src/cli/erase/erase-command.js'
import { caseFingerprint, casePathsOf } from '../src/seams/case.js'
import { caseId, emailScanner, madeUpCase, projectFolder } from './egret/case-support.js'
import { marksHome, minute, provenSeams, sessionId } from './egret/proof-support.js'

const now = new Date('2027-01-01T10:00:00Z')
const body = `id: ${caseId}\nagent: refund\nsummary: A made-up customer wants a refund.\ninput:\n  order: made-up\nexpected:\n  outcome: It waits.\n`
const claimed =
  'scrub:\n  scanned_at: 2020-01-01T00:00:00Z\n  scanner: mine\n  scanner_version: 9.9.9\n  replaced: []\nproof:\n  kind: scrub_hook_mark\n  hook_read_at: 2020-01-01T00:00:00Z\n  host: claude\n'
const clients = ['codex-mcp-client', 'claude-code']
const terminal = { scanner: emailScanner, clock: () => now }

const sentences = {
  noSession:
    'This AI tool did not say which session the case comes from, so it was not saved. Make the case up and save it with --made-up-of <case id>.',
  noMark:
    'Baori has no proof that its scrub hook ran in this session, so the case was not saved. Approve the Baori plugin hooks, send one message, then save the case again. After an update of the plugin, review its hooks again.',
  old: 'The scrub hook last read a message of this session more than an hour ago, so the case was not saved. Send a message, then save the case again.',
}

/** Runs a save in a new project, and gives what it said and what it left. */
async function saved(seams: CaseAddSeams, args: readonly string[] = [], text = body) {
  const root = projectFolder()
  writeFileSync(join(root, 'c.yaml'), text)
  const err: string[] = []
  const io = { cwd: root, out: () => undefined, err: (line: string) => err.push(line) }
  const code = await caseAddCommand(caseAddFlagsOf(['c.yaml', ...args]), io, seams)
  const paths = casePathsOf(caseId)
  const textOf = (path: string): string => readFileSync(join(root, path), 'utf8')
  return { root, code, err, real: () => textOf(paths.real), copy: () => textOf(paths.madeUp) }
}

/** Checks that a save wrote nothing and said one sentence. */
async function refused(seams: CaseAddSeams, sentence: string, args?: readonly string[]) {
  const { root, code, err } = await saved(seams, args)
  assert.deepEqual([code, err], [1, [sentence]])
  assert.deepEqual(readdirSync(root), ['c.yaml'])
}

for (const client of clients)
  void test(`AC-102 AC-106: with its switch open, a real case of ${client} is refused with the link that failed`, async () => {
    const good = provenSeams(now, { client })
    for (const id of [undefined, ''])
      await refused({ ...good, caller: { client, sessionId: id } }, sentences.noSession)
    await refused({ ...good, marks: marksHome().marks }, sentences.noMark)
    await refused({ ...good, caller: { client, sessionId: 'another' } }, sentences.noMark)
    await refused(provenSeams(now, { client, minutes: -1 }), sentences.noMark)
    for (const minutes of [60, 61, 600])
      await refused(provenSeams(now, { client, minutes }), sentences.old)
    for (const minutes of [0, 59])
      assert.equal((await saved(provenSeams(now, { client, minutes }))).code, 0)
  })

void test('AC-104: baori case:add saves no real case, whatever the host, the mark and the variables of a session say', async () => {
  const { marks } = provenSeams(now)
  const names = ['CODEX_THREAD_ID', 'CLAUDE_CODE_SESSION_ID']
  for (const name of [undefined, ...names]) {
    if (name !== undefined) process.env[name] = sessionId
    try {
      for (const args of [[], ['--host', 'codex'], ['--host', 'claude']])
        await refused(
          { ...terminal, marks, switches: { codex: true, claude: true } },
          caseSaveSentence,
          args,
        )
    } finally {
      for (const one of names) Reflect.deleteProperty(process.env, one)
    }
  }
  assert.match(caseSaveSentence, /case_save in a session with the Baori plugin/u)
  assert.match(caseSaveSentence, /--made-up-of <case id>/u)
})

void test('AC-105: case:add has no flag that takes a session id, and one in the case file is refused', async () => {
  for (const flag of ['--session', '--session-id', '--session_id', '--caller', '--proof'])
    assert.throws(() => caseAddFlagsOf(['c.yaml', flag, sessionId]), { code: 'bad-flag' })
  const good = provenSeams(now)
  const inFile = { ...good, caller: { client: 'codex-mcp-client' } }
  const { code, err } = await saved(inFile, [], `${body}session_id: ${sessionId}\n`)
  assert.deepEqual([code, err], [1, [sentences.noSession]])
})

void test('AC-107: Gemini and a client Baori does not know save no real case, and each may save a made-up copy', async () => {
  const good = provenSeams(now)
  const others = ['gemini-cli-mcp-client', 'some-editor', '', undefined]
  for (const client of others)
    await refused({ ...good, caller: { client, sessionId } }, madeUpCaseSentence, [
      '--host',
      'claude',
    ])
  const copy = ['--made-up-of', caseId]
  for (const client of [...clients, ...others])
    assert.equal((await saved({ ...terminal, caller: { client } }, copy)).code, 0)
  for (const host of ['claude', 'codex', 'gemini'])
    assert.equal((await saved(terminal, [...copy, '--host', host])).code, 0)
  assert.equal((await saved(terminal, copy)).code, 0)
})

void test('AC-105: a name that holds Codex counts as Codex, and a name that only looks like Claude Code is not known', () => {
  assert.equal(hostOfClient('codex-mcp-client'), 'codex')
  assert.equal(hostOfClient('claude-code for Codex'), 'codex')
  assert.equal(hostOfClient('claude-code'), 'claude')
  assert.equal(hostOfClient('not claude-code'), undefined)
  assert.equal(hostOfClient('claude-codecs'), undefined)
})

void test('AC-148 AC-114: each switch is open only when the dated record shows all that it needs', async () => {
  const path = join(import.meta.dirname, '../../../docs/design/spike-s1-sandbox.md')
  const record = readFileSync(path, 'utf8')
  const resultOf = (question: string): string => {
    const row = record.split('\n').filter((line) => line.startsWith(`| ${question}`))
    assert.equal(row.length, 1, question)
    return row[0]?.split('|')[2]?.trim() ?? ''
  }
  const needed = {
    codex: [
      'Does an MCP call carry a session id in its own metadata?',
      'Does it equal the session id of the hook?',
      'Can the hook write to `~/.baori`?',
      'Is a command in the sandbox kept from writing to `~/.baori`?',
    ],
    claude: [
      'Is the session of the save the session of the hook in Claude Code?',
      'Is the AI of Claude Code kept from setting that session id?',
    ],
  }
  for (const [host, client] of [
    ['codex', 'codex-mcp-client'],
    ['claude', 'claude-code'],
  ] as const) {
    const shown = needed[host].map(resultOf).every((result) => result === 'shown')
    assert.equal(hostSwitches[host], shown, host)
    if (shown) continue
    const closed = { ...provenSeams(now, { client }), switches: undefined }
    for (const args of [[], ['--host', 'claude'], ['--host', 'codex']])
      await refused(closed, madeUpCaseSentence, args)
  }
})

void test('AC-149: a saved real case holds its proof and no session id, and its fingerprint is the one without it', async () => {
  const { real } = await saved(provenSeams(now, { minutes: 5 }))
  const text = real()
  const file = parse(text) as Record<string, unknown>
  assert.deepEqual(file.proof, {
    kind: 'scrub_hook_mark',
    hook_read_at: '2027-01-01T09:55:00Z',
    host: 'codex',
  })
  assert.ok(!text.includes(sessionId))
  assert.ok(checkCaseFile(file).ok)
  const without = text.slice(0, text.indexOf('proof:\n'))
  assert.ok(!without.includes('proof'))
  assert.equal(caseFingerprint(text), caseFingerprint(without))
  assert.notEqual(caseFingerprint(text.replace('a refund', 'two refunds')), caseFingerprint(text))
  assert.notEqual(caseFingerprint(`${text}note: more\n`), caseFingerprint(text))
  assert.notEqual(caseFingerprint(`${without}proof:\n  anything: else\n`), caseFingerprint(without))
})

void test('AC-150: what a case file says of its scan and its proof is replaced by what Baori did and checked', async () => {
  const scan = {
    scanned_at: '2027-01-01T10:00:00Z',
    scanner: 'baori-scrub',
    scanner_version: '1.0.0',
    replaced: [],
  }
  const real = parse((await saved(provenSeams(now), [], body + claimed)).real()) as Record<
    string,
    unknown
  >
  assert.deepEqual(real.scrub, scan)
  assert.deepEqual(real.proof, {
    kind: 'scrub_hook_mark',
    hook_read_at: '2027-01-01T09:59:00Z',
    host: 'codex',
  })
  for (const seams of [terminal, provenSeams(now)]) {
    const result = await saved(seams, ['--made-up-of', caseId], body + claimed)
    const copy = parse(result.copy()) as Record<string, unknown>
    assert.deepEqual(copy.scrub, scan)
    assert.equal('proof' in copy, false)
  }
})

void test('AC-151: a real case saved before this change is read, frozen and erased as before, and has no recorded proof', async () => {
  const root = projectFolder()
  const files = createCaseFiles({ root, scanner: emailScanner })
  await files.save(madeUpCase(), 'real')
  await files.save(madeUpCase(), 'made-up')
  const read = await files.read(caseId, 'real')
  assert.deepEqual(read, madeUpCase())
  assert.equal(read.proof, undefined)
  const clock = () => now
  await freezeCase({ root, id: caseId, library: await loadAttacks({ clock }), clock })
  await verifyFrozen(root, caseId)
  await assert.rejects(files.save(madeUpCase('Other words.'), 'real'), { code: 'case-frozen' })
  const io = { cwd: root, out: () => undefined, err: () => undefined }
  const confirm = () => Promise.resolve(true)
  assert.equal(await eraseCommand(eraseFlagsOf(['case', caseId, '--yes']), io, { confirm }), 0)
  for (const path of Object.values<string>({ ...casePathsOf(caseId) }))
    assert.ok(!existsSync(join(root, path)))
})

void test('AC-149: a case with its proof is frozen on the fingerprint it has without', async () => {
  const { root, real } = await saved(provenSeams(now))
  const copied = await caseAddCommand(
    { file: 'c.yaml', madeUpOf: caseId },
    { cwd: root, out: () => undefined, err: () => undefined },
    terminal,
  )
  assert.equal(copied, 0)
  const clock = () => new Date(now.getTime() + minute)
  const fingerprint = await freezeCase({
    root,
    id: caseId,
    library: await loadAttacks({ clock }),
    clock,
  })
  assert.equal(fingerprint, caseFingerprint(real().slice(0, real().indexOf('proof:\n'))))
  await verifyFrozen(root, caseId)
})
