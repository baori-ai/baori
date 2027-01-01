import { createServer, type IncomingMessage, type Server } from 'node:http'
import type { AddressInfo } from 'node:net'

import assert from 'node:assert/strict'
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

const refused =
  'showing, erasing or correcting a subject needs a key holding personal-data, a signed-in person approvers.json marks with personalData, or the dev key in fakes mode'

afterEach(() => {
  open?.close()
  open = undefined
})

async function bodyOf(request: IncomingMessage): Promise<string> {
  let text = ''
  for await (const chunk of request) text += String(chunk)
  return text
}

function firstOf(heard: readonly Heard[]): Heard {
  const [first] = heard
  assert.ok(first !== undefined, 'the guard heard nothing')
  return first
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

void test('memory rule 13: baori subject:show shows a subject through the guard with the dev key by default', async () => {
  const heard: Heard[] = []
  const url = await guardAnswering(200, { kind: 'customer', records: [] }, heard)
  const io = keep(process.cwd())
  assert.equal(await main(['subject:show', 'customer', 'c-42', '--url', url], io), 0)
  assert.equal(firstOf(heard).path, '/api/subjects/show')
  assert.equal(firstOf(heard).authorization, `Bearer ${devKey}`)
  assert.deepEqual(JSON.parse(firstOf(heard).body), { kind: 'customer', id: 'c-42' })
  assert.match(io.lines.join('\n'), /"kind": "customer"/)
})

void test('memory rule 13: baori subject:erase erases a subject with an operator key and says the refusal of any other', async () => {
  const heard: Heard[] = []
  open = createServer((request, response) => {
    void bodyOf(request).then((body) => {
      heard.push({ path: request.url, authorization: request.headers.authorization, body })
      const holds = request.headers.authorization === 'Bearer operator-and-personal-data'
      response.writeHead(holds ? 200 : 403, { 'content-type': 'application/json' })
      response.end(JSON.stringify(holds ? { erased: 3 } : { error: refused }))
    })
  })
  await new Promise<void>((done) => open?.listen(0, '127.0.0.1', done))
  const url = `http://127.0.0.1:${String((open.address() as AddressInfo).port)}`
  const io = keep(process.cwd())
  const erase = ['subject:erase', 'customer', 'c-42', '--url', url, '--key']
  assert.equal(await main([...erase, 'operator-and-personal-data'], io), 0)
  assert.equal(await main([...erase, 'operator-only'], io), 1)
  assert.deepEqual(
    heard.map((one) => [one.path, one.authorization]),
    [
      ['/api/subjects/erase', 'Bearer operator-and-personal-data'],
      ['/api/subjects/erase', 'Bearer operator-only'],
    ],
  )
  assert.match(io.lines.join('\n'), /"erased": 3/)
  assert.deepEqual(io.errors, [refused])
})

void test('memory rule 13: a subject command refuses a command with no id or no guard, with the usage', async () => {
  const io = keep(process.cwd())
  assert.equal(await main(['subject:erase', 'customer', '--url', 'http://127.0.0.1:1'], io), 1)
  assert.equal(await main(['subject:show', 'customer', 'c-42', '--url', 'x', '--port', '1'], io), 1)
  assert.equal(await main(['subject:show', 'customer', 'c-42', 'c-43', '--url', 'x'], io), 1)
  assert.equal(await main(['subject:show', 'customer', 'c-42'], io), 1)
  assert.match(io.errors[0] ?? '', /needs the subject's kind and id/)
  assert.match(io.errors[1] ?? '', /has no flag --port/)
  assert.match(io.errors[2] ?? '', /takes one subject/)
  assert.match(io.errors[3] ?? '', /needs --url/)
})

void test('memory rule 13: a guard answer with no sentence is said by its status', async () => {
  const url = await guardAnswering(500, {}, [])
  const io = keep(process.cwd())
  assert.equal(await main(['subject:show', 'customer', 'c-42', '--url', url], io), 1)
  assert.deepEqual(io.errors, ['The guard answered 500.'])
})
