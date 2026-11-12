import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Event } from '@baori/contract'

import { STORY_REFUSAL, storyAnswer, storyFetch, tellFromPage } from '../src/data/story-fetch.js'
import {
  fillStory,
  readStory,
  STORY_SLOT,
  storyTemplate,
  type StoryData,
} from '../src/data/story-file.js'
import { refundEvents, refundPlan } from './events-support.js'
import { heldRow } from './page-support.js'

const row = { ...heldRow, id: 'run_done', state: 'completed', pendingApprovals: 0 }

const storyOf = (events: readonly Event[] = refundEvents()): StoryData => ({
  version: 1,
  agent: 'refund',
  run: row,
  plan: refundPlan(),
  events,
})

const TEMPLATE = `<html><body><div id="root"></div>${STORY_SLOT}<script type="module">go()</script></body></html>`

const slotOf = (html: string): string =>
  /<script type="application\/json" id="baori-story">([\s\S]*?)<\/script>/.exec(html)?.[1] ?? ''

void test('AC-1: a filled story reads back equal, and text in it cannot end the script', () => {
  const [first, ...rest] = refundEvents()
  assert.ok(first !== undefined)
  const sly = { ...first, input: { body: 'Refund </script><script>alert(1)</script> and $& $1' } }
  const story = storyOf([sly, ...rest])
  const html = fillStory(TEMPLATE, story)
  const slot = slotOf(html)
  assert.ok(!slot.includes('<'), 'no < left in the slot')
  assert.deepEqual(readStory(slot), JSON.parse(JSON.stringify(story)))
  assert.ok(html.endsWith('<script type="module">go()</script></body></html>'))
})

void test('AC-2: a template without the slot is refused, and anything not a story reads as none', () => {
  assert.throws(() => fillStory('<html></html>', storyOf()), /no slot for the story/)
  for (const text of [null, undefined, 'null', '{oops', '[]']) {
    assert.equal(readStory(text), undefined, String(text))
  }
  const story = storyOf()
  for (const broken of [
    { ...story, version: 2 },
    { ...story, events: undefined },
    { ...story, plan: 'refund' },
    { ...story, agent: 7 },
    { ...story, run: { ...row, id: 3 } },
    { ...story, run: null },
  ]) {
    assert.equal(readStory(JSON.stringify(broken)), undefined, JSON.stringify(broken).slice(0, 40))
  }
})

const bodyOf = (story: StoryData, address: string): unknown =>
  JSON.parse(storyAnswer(story, 'GET', address).body)

void test('AC-3: the story answers each route the view reads, and refuses the rest', () => {
  const story = storyOf()
  assert.deepEqual(bodyOf(story, '/api/agents'), {
    agents: [{ agent: 'refund', digest: 'story', title: 'Refund', module: 'support' }],
    mode: 'story',
    allowRemote: false,
  })
  const agent = bodyOf(story, '/api/agents/refund') as { readonly samples: unknown[] }
  assert.deepEqual(agent.samples, [])
  assert.deepEqual(bodyOf(story, '/api/runs'), { runs: [row] })
  assert.deepEqual(bodyOf(story, '/api/runs/run_done'), {
    run: { id: 'run_done', status: 'completed', agent: 'refund' },
    plan: story.plan,
  })
  assert.deepEqual(bodyOf(story, '/api/approvals'), { approvals: [] })
  assert.deepEqual(bodyOf(story, '/api/parked'), { parked: [] })
  const stream = storyAnswer(story, 'GET', '/api/runs/run_done/events?from=5')
  assert.equal(stream.type, 'text/event-stream')
  const first = JSON.parse(stream.body.split('\n\n')[0]?.replace('data: ', '') ?? '{}') as Event
  assert.equal(first.seq, 5)
  assert.equal(
    storyAnswer(story, 'GET', '/api/runs/run_done/events').body.split('\n\n').length,
    story.events.length + 1,
  )
  for (const [method, address] of [
    ['POST', '/api/runs'],
    ['GET', '/api/keys'],
    ['GET', '/api/agents/other'],
    ['GET', '/api/runs/other'],
    ['GET', '/api/runs/other/events'],
  ] as const) {
    const answer = storyAnswer(story, method, address)
    assert.equal(answer.status, 403, `${method} ${address}`)
    assert.deepEqual(JSON.parse(answer.body), { error: STORY_REFUSAL })
  }
})

void test('AC-3: the story fetch answers a string, a URL and a request alike', async () => {
  const story = storyOf()
  const plan = { ...story.plan }
  delete plan.title
  delete plan.module
  const bare: StoryData = { ...story, plan }
  const fetched = storyFetch(bare)
  const fromString = await fetched('/api/agents')
  assert.deepEqual(((await fromString.json()) as { agents: unknown[] }).agents, [
    { agent: 'refund', digest: 'story' },
  ])
  const fromUrl = await fetched(new URL('http://localhost/api/runs'))
  assert.equal(fromUrl.headers.get('content-type'), 'application/json')
  const posted = await fetched(new Request('http://localhost/api/runs', { method: 'POST' }), {
    method: 'POST',
  })
  assert.equal(posted.status, 403)
})

void test('FR-5: the template is read past the cache, and a missing one says to build', async () => {
  const asked: { url: string; cache: string | undefined }[] = []
  const answering =
    (ok: boolean): typeof fetch =>
    (input, init) => {
      asked.push({ url: input as string, cache: init?.cache })
      return Promise.resolve(new Response('<html>t</html>', { status: ok ? 200 : 404 }))
    }
  assert.equal(await storyTemplate(answering(true)), '<html>t</html>')
  assert.deepEqual(asked, [{ url: '/assets/story.html', cache: 'no-store' }])
  await assert.rejects(storyTemplate(answering(false)), /not built yet: run npm run build/)
})

void test('FR-4: a page holding a story answers fetch from it; an empty slot leaves fetch alone', async () => {
  const before = globalThis.fetch
  const page = (text: string | null) => ({
    getElementById: () => ({ textContent: text }) as unknown as HTMLElement,
  })
  try {
    assert.equal(tellFromPage(page('null')), undefined)
    assert.equal(globalThis.fetch, before)
    assert.equal(tellFromPage({ getElementById: () => null }), undefined)
    const story = tellFromPage(page(JSON.stringify(storyOf())))
    assert.equal(story?.agent, 'refund')
    const answer = await fetch('/api/runs')
    assert.deepEqual(await answer.json(), { runs: [row] })
  } finally {
    globalThis.fetch = before
  }
})
