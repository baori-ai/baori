import assert from 'node:assert/strict'
import { mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { createServer, type IncomingMessage, type Server } from 'node:http'
import type { AddressInfo } from 'node:net'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { afterEach, test } from 'node:test'

import { devKey } from '@baori/contract'

import { main } from '../src/cli/main.js'
import { keep } from './cli-support.js'

interface Heard {
  readonly path: string | undefined
  readonly authorization: string | undefined
  readonly body: string
}

let open: Server | undefined

afterEach(() => {
  open?.close()
  open = undefined
})

async function bodyOf(request: IncomingMessage): Promise<string> {
  let text = ''
  for await (const chunk of request) text += String(chunk)
  return text
}

async function guardAnswering(status: number, answer: object, heard: Heard[]): Promise<string> {
  open = createServer((request, response) => {
    void bodyOf(request).then((body) => {
      heard.push({ path: request.url, authorization: request.headers.authorization, body })
      response.writeHead(status, { 'content-type': 'application/json' })
      response.end(JSON.stringify(answer))
    })
  })
  await new Promise<void>((done) => open?.listen(0, '127.0.0.1', done))
  return `http://127.0.0.1:${String((open.address() as AddressInfo).port)}`
}

const record = 'customer-notes.email'
const correcting = (url: string, ...more: string[]): string[] => [
  'subject:correct',
  'customer',
  'c-42',
  '--record',
  record,
  '--text',
  'new.address@example.com',
  '--url',
  url,
  ...more,
]

// @obligation AC-39
void test('subject:correct sends the correction and key:create accepts personal-data', async () => {
  const heard: Heard[] = []
  const url = await guardAnswering(200, { corrected: record }, heard)
  const io = keep(process.cwd())
  assert.equal(await main(correcting(url), io), 0, io.errors.join('\n'))
  const [sent] = heard
  assert.equal(sent?.path, '/api/subjects/correct')
  assert.equal(sent.authorization, `Bearer ${devKey}`)
  assert.deepEqual(JSON.parse(sent.body), {
    kind: 'customer',
    id: 'c-42',
    record,
    text: 'new.address@example.com',
  })
  assert.deepEqual(io.lines, [`Corrected ${record}.`])
  const root = mkdtempSync(join(tmpdir(), 'baori-keys-'))
  try {
    const made = keep(root)
    assert.equal(await main(['key:create', 'privacy', '--can', 'personal-data'], made), 0)
    const kept = readFileSync(join(root, '.baori', 'keys.json'), 'utf8')
    assert.deepEqual(
      (JSON.parse(kept) as { keys: { permissions: string[] }[] }).keys[0]?.permissions,
      ['personal-data'],
    )
    const wrong = keep(root)
    assert.equal(await main(['key:create', 'other', '--can', 'personal-date'], wrong), 1)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

void test('subject:correct prints the refusal of the guard and fails', async () => {
  const refused =
    'showing, erasing or correcting a subject needs a key holding personal-data, a signed-in person approvers.json marks with personalData, or the dev key in fakes mode'
  const heard: Heard[] = []
  const url = await guardAnswering(403, { error: refused }, heard)
  const io = keep(process.cwd())
  assert.equal(await main(correcting(url, '--key', 'k1'), io), 1)
  assert.equal(heard[0]?.authorization, 'Bearer k1')
  assert.deepEqual(io.errors, [refused])
})

void test('subject:correct with an answer that carries no sentence or no record says what it can', async () => {
  const silent = keep(process.cwd())
  assert.equal(await main(correcting(await guardAnswering(500, {}, [])), silent), 1)
  assert.deepEqual(silent.errors, ['The guard answered 500.'])
  open?.close()
  const bare = keep(process.cwd())
  assert.equal(await main(correcting(await guardAnswering(200, {}, [])), bare), 0)
  assert.deepEqual(bare.lines, [`Corrected ${record}.`])
})

void test('subject:correct refuses a command with no subject, record, text or guard, with the usage', async () => {
  const io = keep(process.cwd())
  const url = 'http://127.0.0.1:1'
  for (const args of [
    ['subject:correct', 'customer', '--record', record, '--text', 'x', '--url', url],
    [
      'subject:correct',
      'customer',
      'c-42',
      'c-43',
      '--record',
      record,
      '--text',
      'x',
      '--url',
      url,
    ],
    ['subject:correct', 'customer', 'c-42', '--text', 'x', '--url', url],
    ['subject:correct', 'customer', 'c-42', '--record', record, '--text', ' ', '--url', url],
    ['subject:correct', 'customer', 'c-42', '--record', record, '--text', 'x'],
    [
      'subject:correct',
      'customer',
      'c-42',
      '--record',
      record,
      '--text',
      'x',
      '--url',
      url,
      '--port',
      '1',
    ],
  ]) {
    assert.equal(await main(args, io), 1, args.join(' '))
  }
  assert.match(io.errors[0] ?? '', /needs the subject's kind and id/u)
  assert.match(io.errors[1] ?? '', /takes one subject/u)
  assert.match(io.errors[2] ?? '', /needs --record/u)
  assert.match(io.errors[3] ?? '', /needs --text/u)
  assert.match(io.errors[4] ?? '', /needs --url/u)
  assert.match(io.errors[5] ?? '', /has no flag --port/u)
  assert.match(io.errors[5] ?? '', /baori subject:correct <kind> <id> --record/u)
})
