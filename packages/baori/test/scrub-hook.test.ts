import assert from 'node:assert/strict'
import { mkdtempSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { Readable } from 'node:stream'
import { test } from 'node:test'

import { fileAskedStore } from '../src/cli/hook/asked-store.js'
import { readPromptInput } from '../src/cli/hook/prompt-input.js'
import { runScrubHook } from '../src/cli/hook/scrub-hook-entry.js'
import { scrubHook } from '../src/cli/hook/scrub-hook.js'

const hash = String.fromCharCode(35)
const store = () => fileAskedStore(mkdtempSync(join(tmpdir(), 'scrub-asked-')))
const call = (prompt: string, sessionId = 's-1'): string =>
  JSON.stringify({ session_id: sessionId, hook_event_name: 'UserPromptSubmit', prompt })

// @obligation AC-10
void test('AC-10 a prompt with an email is blocked with the friendly copy and the prompt appears nowhere', () => {
  const prompt = 'Please write to maria.private@corp.test about the refund'
  const outcome = scrubHook(call(prompt), { store: store() })
  const reply = JSON.parse(outcome.stdout) as { decision: string; reason: string }
  assert.equal(outcome.code, 0)
  assert.equal(reply.decision, 'block')
  assert.match(reply.reason, /1 email address/)
  assert.match(reply.reason, /replace each email address with a made-up one/)
  assert.ok(!outcome.stdout.includes('maria.private'))
  assert.ok(!outcome.stdout.includes('refund'))
})

// @obligation AC-10
void test('AC-10 a clean prompt exits 0 with no output', () => {
  const outcome = scrubHook(call('Refactor the parser to return a result.'), { store: store() })
  assert.deepEqual(outcome, { stdout: '', code: 0 })
})

// @obligation AC-10
void test('AC-10 every structured kind blocks, a lone date does not', () => {
  const blocked = [
    'call 06-12345678',
    'pay NL91 ABNA 0417 1643 00',
    'card 4111 1111 1111 1111',
    'from 192.168.1.45',
    'send to Hoofdstraat 12',
    `order ${hash}48213`,
    'customer 4410923',
    'BSN 111222333',
  ]
  for (const prompt of blocked) {
    assert.match(scrubHook(call(prompt), { store: store() }).stdout, /"decision":"block"/, prompt)
  }
  assert.equal(scrubHook(call('release on 15 March 2030'), { store: store() }).stdout, '')
})

// @obligation AC-10
void test('AC-10 the names question is asked once per session, in the exact words', () => {
  const memory = store()
  const prompt = 'Ask Maria Garcia for the file'
  const first = JSON.parse(scrubHook(call(prompt), { store: memory }).stdout) as {
    decision: string
    reason: string
  }
  assert.equal(first.decision, 'block')
  assert.equal(first.reason, 'Any real names in there? Replace them with made-up ones.')
  assert.equal(scrubHook(call(prompt), { store: memory }).stdout, '')
  assert.match(scrubHook(call(prompt, 's-2'), { store: memory }).stdout, /real names/)
  assert.equal(scrubHook(call(prompt, ''), { store: memory }).stdout, '')
})

// @obligation AC-10
void test('AC-10 a structured finding wins over the names question and does not use it up', () => {
  const memory = store()
  assert.match(
    scrubHook(call('Ask Maria Garcia at a@corp.test'), { store: memory }).stdout,
    /email address/,
  )
  assert.match(scrubHook(call('Ask Maria Garcia'), { store: memory }).stdout, /real names/)
})

// @obligation AC-10
void test('AC-10 input that is not the hook JSON blocks in words and never echoes the input', () => {
  for (const input of ['not json secret@corp.test', '42', 'null', '{"prompt": 7}']) {
    const outcome = scrubHook(input, { store: store() })
    assert.match(outcome.stdout, /could not read that message/)
    assert.ok(!outcome.stdout.includes('secret'))
  }
  assert.equal(readPromptInput(call('hi'))?.sessionId, 's-1')
  assert.equal(readPromptInput('{"prompt":"x"}')?.sessionId, '')
})

// @obligation AC-10
void test('AC-10 the process entry reads stdin and writes only the outcome, nothing for a clean prompt', async () => {
  const written: string[] = []
  const out = { write: (text: string | Uint8Array) => (written.push(String(text)), true) }
  const blocked = await runScrubHook(Readable.from([call('mail a@corp.test')]), out, {
    store: store(),
  })
  assert.equal(blocked, 0)
  assert.equal(written.length, 1)
  assert.ok(!(written[0] ?? '').includes('a@corp.test'))
  const clean = await runScrubHook(Readable.from([Buffer.from(call('Fix the parser'))]), out, {
    store: store(),
  })
  assert.equal(clean, 0)
  assert.equal(written.length, 1)
})

// @obligation AC-10
void test('AC-10 the asked store uses a folder of this user only, never follows a link and never fails the hook', async () => {
  const { chmodSync, readFileSync, symlinkSync, writeFileSync } = await import('node:fs')
  const { createHash } = await import('node:crypto')
  const shared = mkdtempSync(join(tmpdir(), 'scrub-shared-'))
  chmodSync(shared, 0o777)
  const open = fileAskedStore(shared)
  open.mark('s-1')
  assert.equal(open.asked('s-1'), false)
  const own = mkdtempSync(join(tmpdir(), 'scrub-own-'))
  const target = join(own, '..', `${String(Date.now())}-target`)
  writeFileSync(target, 'kept')
  const marker = join(own, createHash('sha256').update('s-2').digest('hex').slice(0, 32))
  symlinkSync(target, marker)
  const linked = fileAskedStore(own)
  linked.mark('s-2')
  assert.equal(readFileSync(target, 'utf8'), 'kept')
  assert.equal(linked.asked('s-2'), false)
  const missing = fileAskedStore(join(own, 'file-not-folder'))
  writeFileSync(join(own, 'file-not-folder'), '')
  missing.mark('s-3')
  assert.equal(missing.asked('s-3'), false)
  const outcome = scrubHook(call('Ask Maria Garcia about it'), { store: open })
  assert.match(outcome.stdout, /real names/)
})
