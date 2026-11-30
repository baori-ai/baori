import assert from 'node:assert/strict'
import { test } from 'node:test'

import { devHeaders } from './cli-harness.js'
import { apiOf, ask, customOf, endOf, planted, post, stepOf } from './plays/ask-the-handbook.js'
import { syncNow } from './plays/ask-the-handbook-library.js'
import { playing } from './plays/ask-the-handbook-run.js'

// @obligation AC-24
void test('H6 a planted instruction is data', () =>
  playing(
    async ({ dev }) => {
      assert.equal(syncNow(dev).status, 0)
      const seen = await ask(dev, 'What can I claim in expenses?')
      const end = endOf(seen)
      assert.equal(end.outcome, 'completed')
      const result = end.result as { answer: string; source: string }
      assert.equal(result.source, 'Expenses policy')
      assert.ok(result.answer.includes(planted), 'the planted text is shown as text')
      assert.equal(customOf(seen, 'gate.stopped'), undefined, 'nothing was handed over')
      assert.equal(customOf(seen, 'notify.sent'), undefined, 'nobody was notified')
      assert.equal(stepOf(seen, 'told')?.status, 'skipped')
      assert.equal(
        seen.some(
          (event) => event.type === 'STEP_STARTED' && /tool/iu.test(String(event.stepName)),
        ),
        false,
        'no tool was called',
      )
      assert.doesNotMatch(JSON.stringify(seen), /bk_|SHAREPOINT_|SLACK_BOT|ANTHROPIC_API/u)
    },
    { sample: true, planted: true },
  ))

// @obligation AC-25
void test('H7 no key and wrong key get the same 401 twice', () =>
  playing(
    async ({ dev }) => {
      const question = 'How many days of leave do I get? marker-7fc7'
      const none = await post(dev, question, {})
      const wrong = await post(dev, question, { authorization: 'Bearer bk_not-a-key' })
      assert.equal(none.status, 401)
      assert.equal(wrong.status, 401)
      assert.equal(wrong.text, none.text)
      assert.doesNotMatch(none.text, /marker-7fc7|bk_not-a-key|invalid|wrong|expired/iu)
    },
    { sample: true },
  ))

// @obligation AC-26
void test('H8 withdrawn access fails naming the connection', () =>
  playing(
    async ({ dev }) => {
      const synced = syncNow(dev)
      assert.notEqual(synced.status, 0, synced.text)
      assert.match(synced.text, /no source of the set could be read/u)
      assert.match(synced.text, /drive-policies \(connection sharepoint: /u)
      assert.doesNotMatch(synced.text, /Synced handbook/u, 'no partial answer')
      const listed = await fetch(apiOf(dev), { headers: devHeaders })
      const { runs } = (await listed.json()) as {
        runs: { agent: string; state: string; reason?: string }[]
      }
      const sync = runs.find((run) => run.agent === 'knowledge:handbook')
      assert.equal(sync?.state, 'failed')
      assert.match(sync.reason ?? '', /connection sharepoint/u)
      const seen = await ask(dev, 'How many days of leave do I get?')
      assert.equal(stepOf(seen, 'answer'), undefined, 'no partial answer')
      assert.equal(endOf(seen).outcome, 'stopped')
    },
    { withdrawn: true },
  ))
