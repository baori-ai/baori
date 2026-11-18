import { createServer, type Server } from 'node:http'
import type { AddressInfo } from 'node:net'

import assert from 'node:assert/strict'
import { afterEach, test } from 'node:test'

import { main } from '../src/cli/main.js'
import { keep } from './cli-support.js'

let open: Server | undefined

afterEach(() => {
  open?.close()
  open = undefined
})

const report = {
  set: 'policies',
  new: ['returns.md'],
  changed: null,
  deleted: null,
  waiting: null,
  unchanged: 0,
  unstructured: null,
  personal: null,
  notRead: null,
  refused: null,
  failed: null,
  embedding: 'large',
  toEmbed: 2,
  cost: { tokensIn: 40, money: { amount: 0.000004, currency: 'USD' } },
}

const reRead = { set: 'policies', from: 'small', to: 'large', copy: 'policies@large' }

async function guardAnswering(switched: boolean): Promise<string> {
  open = createServer((request, response) => {
    request.resume()
    request.on('end', () => {
      response.writeHead(200, { 'content-type': 'application/json' })
      const done = { Documents: 1, Embedded: 2, Waiting: 0, Removed: 0, Outcome: 'synced' }
      response.end(
        JSON.stringify(
          request.url?.endsWith('/plan') === true
            ? { report, token: 'sync_1', reRead }
            : { report, applied: done, ...(switched ? { switched } : {}) },
        ),
      )
    })
  })
  await new Promise<void>((done) => open?.listen(0, '127.0.0.1', done))
  return `http://127.0.0.1:${String((open.address() as AddressInfo).port)}`
}

const noTerminal = { buildGuard: () => Promise.resolve(''), terminal: () => undefined }

void test('AC-46: knowledge:sync names the re-read a changed model plans, before its cost and the one go-ahead, and says the switch', async () => {
  const io = keep(process.cwd())
  const url = await guardAnswering(true)
  assert.equal(await main(['knowledge:sync', 'policies', '--url', url, '--yes'], io, noTerminal), 0)
  const reReadAt = io.lines.findIndex((line) => line.startsWith('Re-read of policies'))
  const costAt = io.lines.findIndex((line) => line.startsWith('Embeddings:'))
  assert.ok(reReadAt >= 0 && reReadAt < costAt, io.lines.join('\n'))
  assert.match(io.lines[reReadAt] ?? '', /made with small and it is pinned to large/u)
  assert.match(io.lines.join('\n'), /Switched policies to large/u)
})

void test('AC-48: a re-read that did not finish says the old vectors still answer and the next sync resumes it', async () => {
  const io = keep(process.cwd())
  const url = await guardAnswering(false)
  assert.equal(await main(['knowledge:sync', 'policies', '--url', url, '--yes'], io, noTerminal), 0)
  const printed = io.lines.join('\n')
  assert.match(printed, /Searches keep the old vectors until the re-read is complete/u)
  assert.match(printed, /the next sync resumes it/u)
})
