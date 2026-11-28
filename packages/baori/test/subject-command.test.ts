import assert from 'node:assert/strict'
import { createServer, type Server } from 'node:http'
import type { AddressInfo } from 'node:net'
import { test } from 'node:test'

import { notesIn, subjectCommand, subjectFlagsOf } from '../src/cli/subject/subject-command.js'

const olderKeys =
  'Memory records written under a memory key older than BAORI_MEMORY_KEY_PREVIOUS cannot be matched by this erase and may remain.'

/** A guard that answers every subject call with one status and body. */
async function guardAnswering(
  status: number,
  body: unknown,
): Promise<{ url: string; server: Server }> {
  const server = createServer((_request, response) => {
    response.writeHead(status, { 'Content-Type': 'application/json' })
    response.end(JSON.stringify(body))
  })
  await new Promise<void>((done) => server.listen(0, '127.0.0.1', done))
  const { port } = server.address() as AddressInfo
  return { url: `http://127.0.0.1:${String(port)}`, server }
}

const ioOf = () => {
  const out: string[] = []
  const err: string[] = []
  return {
    io: { cwd: '.', out: (line: string) => out.push(line), err: (line: string) => err.push(line) },
    out,
    err,
  }
}

// @obligation AC-28
void test('AC-28: subject:erase prints each note of the erase answer as a sentence the person reads', async () => {
  const { url, server } = await guardAnswering(200, {
    kind: 'customer',
    records: 1,
    notes: [olderKeys],
  })
  try {
    const { io, out, err } = ioOf()
    const code = await subjectCommand(
      subjectFlagsOf('erase', ['customer', 'ana@example.com', '--url', url]),
      io,
    )
    assert.equal(code, 0)
    assert.match(out.join('\n'), /"notes"/u)
    assert.deepEqual(err, [olderKeys])
  } finally {
    server.close()
  }
})

// @obligation AC-27
void test('AC-27: subject:erase with no erase salt on the guard prints the guard sentence and fails', async () => {
  const sentence = 'BAORI_ERASE_SALT is not set, so nothing was erased.'
  const { url, server } = await guardAnswering(409, { error: sentence })
  try {
    const { io, err } = ioOf()
    const code = await subjectCommand(
      subjectFlagsOf('erase', ['customer', 'ana@example.com', '--url', url]),
      io,
    )
    assert.equal(code, 1)
    assert.equal(err.length, 1)
  } finally {
    server.close()
  }
})

void test('an answer with no notes, or notes that are not sentences, prints no note', () => {
  assert.deepEqual(notesIn(null), [])
  assert.deepEqual(notesIn({ records: 1 }), [])
  assert.deepEqual(notesIn({ notes: 'one' }), [])
  assert.deepEqual(notesIn({ notes: [olderKeys, 3] }), [olderKeys])
})
