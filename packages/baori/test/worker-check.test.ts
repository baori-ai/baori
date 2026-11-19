import assert from 'node:assert/strict'
import { test } from 'node:test'

import { z } from 'zod'

import { Tool, type Ticket } from '../src/index.js'
import type { PathIndex } from '../src/worker/sealed/path-index.js'
import { answerCheck } from '../src/worker/sealed/answers/check.js'

class Verify extends Tool {
  override readonly slow = true
  override readonly checkBack = '5m'
  override readonly output = z.object({ verified: z.boolean() })
  readonly seen: string[] = []
  answer: unknown = undefined

  override check(_input: never, context: { readonly ticket: Ticket }): unknown {
    this.seen.push(context.ticket.url)
    if (this.answer instanceof Error) throw this.answer
    return this.answer
  }
}

const indexOf = (tool: Tool): PathIndex =>
  ({
    agent: 'a',
    steps: new Map([['verify', { instance: tool }]]),
    agents: new Map(),
  }) as unknown as PathIndex

const body = {
  agent: 'a',
  path: 'verify',
  input: {},
  ticket: { url: 'https://t/1', deadline: '2026-11-19T10:00:00Z' },
}

void test('AC-34: the check gets the step ticket and a finished job is ready with its answer', async () => {
  const tool = new Verify()
  assert.deepEqual(await answerCheck(indexOf(tool), body), { ready: false })
  tool.answer = { verified: true }
  assert.deepEqual(await answerCheck(indexOf(tool), body), {
    ready: true,
    output: { verified: true },
  })
  assert.deepEqual(tool.seen, ['https://t/1', 'https://t/1'])
})

void test('AC-26: a check answer of the wrong shape is refused and never given to the run', async () => {
  const tool = new Verify()
  tool.answer = { verified: 'yes' }
  await assert.rejects(answerCheck(indexOf(tool), body), /schema refuses/)
  tool.answer = new Error('down')
  await assert.rejects(
    answerCheck(indexOf(tool), { ...body, ticket: undefined }),
    /check threw: down/,
  )
  await assert.rejects(answerCheck(indexOf(new Tool()), body), /not a slow tool with a check/)
})
