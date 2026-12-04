import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'

import type { Browser } from 'playwright'

import { SidePanel } from '../src/components/panel/SidePanel.js'
import { LearnedList } from '../src/components/learning/LearnedList.js'
import { LessonEvidence } from '../src/components/learning/LessonEvidence.js'
import type { Clock } from '../src/data/clock.js'
import { createLearningApi, NOT_LEARNED } from '../src/data/learning/learning-api.js'
import { stepUpTransport } from '../src/data/stepup/step-up.js'
import type { Transport } from '../src/data/api.js'
import type { Actions } from '../src/hooks/use-actions.js'
import { runChange } from '../src/hooks/learning/use-learned.js'
import {
  LEARNED_WORDS,
  focusKey,
  initialLearned,
  originText,
  reduceLearned,
  stateText,
  type LearnedEvent,
  type LearnedRow,
  type LearnedState,
} from '../src/state/learning/learned.js'
import {
  EVIDENCE_WORDS,
  confidenceText,
  lessonEvidence,
} from '../src/state/learning/lesson-evidence.js'
import type { ApprovalState } from '../src/state/run-state.js'
import { STEP_UP_WORDS } from '../src/state/stepup/stepup.js'
import { emptyView, type ViewState } from '../src/state/view-state.js'
import { packageRoot } from './bundle-support.js'
import { tokensCss } from './tokens-support.js'
import { axeViolations, openBrowser } from './walk-support.js'

const NAME = 'Maria Okonkwo'
const noop = (): void => undefined
const resolved = (): Promise<void> => Promise.resolve()
const clock: Clock = { now: () => 1000, every: () => noop, after: () => noop }
const verbs = ['play', 'select', 'answer', 'freshRead', 'settle', 'budget']
const actions = Object.fromEntries(verbs.map((verb) => [verb, resolved])) as unknown as Actions

const has = (page: string, ...words: readonly string[]): void => {
  for (const word of words) assert.ok(page.includes(word), `the page shows ${word}`)
}

const card = {
  lesson: 'L-01M804BX743JSRJZK9P7MTRT0E',
  agent: 'refund',
  kind: 'knowledge',
  path: 'data',
  text: 'Refunds need the receipt',
  confidence: 0.8,
  approver: NAME,
  evidence: {
    reason: 'three hand-overs',
    rationale: 'people asked for the receipt each time',
    runs: ['run-1'],
    roles: [{ role: 'support', people: 3 }, { role: 'finance', people: 1 }, { role: NAME }],
    data: { handOvers: 3, share: 0.125, who: NAME },
    people: [NAME],
  },
}

const lessonApproval: ApprovalState = {
  path: 'propose',
  id: 'ap-lesson',
  status: 'pending',
  approvers: ['approve-lessons'],
  count: 1,
  shows: card,
  proposed: { text: card.text },
  canChange: ['text'],
  bound: false,
  notes: [],
}

const panel = (approval: ApprovalState): string => {
  const state: ViewState = {
    ...emptyView,
    run: { ...emptyView.run, approvals: { [approval.path]: approval } },
  }
  const props = { state, path: approval.path, actions, clock, dispatch: noop }
  return renderToStaticMarkup(createElement(SidePanel, props))
}

const evidenceOf = (shows: Readonly<Record<string, unknown>>): string =>
  renderToStaticMarkup(createElement(LessonEvidence, { shows }))

// @obligation AC-46
void test('AC: the approval panel shows lesson evidence and no name', () => {
  const page = panel(lessonApproval)
  const evidence = page.indexOf(EVIDENCE_WORDS.title)
  assert.ok(evidence >= 0 && evidence < page.indexOf('>Approve<'), 'evidence before the buttons')
  has(page, 'three hand-overs', 'people asked for the receipt each time', '80%', 'handOvers: 3')
  has(page, 'share: 0.13', 'support: 3 people', 'finance: 1 person')
  assert.ok(!page.includes(NAME), 'a name in the input never renders')
  const answered = panel({ ...lessonApproval, status: 'approved', by: 'omar' })
  assert.ok(answered.includes(EVIDENCE_WORDS.title) && !answered.includes(NAME))
  const plain = panel({ ...lessonApproval, approvers: ['finance'], shows: { amount: 40 } })
  assert.ok(!plain.includes(EVIDENCE_WORDS.title) && plain.includes('amount'))
})

void test('AC-46: evidence with nothing to read says so, and odd values are dropped', () => {
  for (const shows of [{}, { evidence: { reason: '  ' } }, { evidence: [] }])
    assert.equal(lessonEvidence(shows), undefined)
  const bare = lessonEvidence({ evidence: { reason: 'x', data: [1], roles: 'support' } })
  assert.deepEqual(bare, {
    reason: 'x',
    rationale: '',
    data: [],
    confidence: 'not given',
    roles: [],
  })
  assert.equal(confidenceText(1.5), 'not given')
  assert.equal(confidenceText(0), '0%')
  has(evidenceOf({}), EVIDENCE_WORDS.missing, 'role="alert"')
  has(evidenceOf({ evidence: { reason: 'x' } }), EVIDENCE_WORDS.noData, EVIDENCE_WORDS.noRoles)
})

const plainRow = {
  id: 'entry-faq',
  family: 'knowledge',
  set: 'faq',
  entry: 'refunds',
  version: 1,
  origin: 'learned',
  state: 'approved',
  lesson: 'L-01M804BX743JSRJZK9P7MTRT0E',
  evidence: ['run-1', 'run-2'],
  at: '2026-11-22T09:00:00Z',
}

const row = (version: number, more: Partial<LearnedRow> = {}): LearnedRow => ({
  ...plainRow,
  approvedBy: 'omar',
  version,
  ...more,
})

const fold = (events: readonly LearnedEvent[], from: LearnedState = initialLearned): LearnedState =>
  events.reduce(reduceLearned, from)

const list = (state: LearnedState): string =>
  renderToStaticMarkup(
    createElement(LearnedList, { state, more: noop, toggleVersions: noop, change: noop }),
  )

const ready = fold([{ type: 'loaded', rows: [row(2)], cursor: 'next' }])
const id = 'entry-faq'
const opened = fold(
  [
    { type: 'versions', id },
    { type: 'versionsLoaded', id, rows: [row(2), plainRow] },
  ],
  ready,
)

// @obligation AC-47
void test('AC: the learned list states and rows', () => {
  has(list(initialLearned), LEARNED_WORDS.loading)
  has(list(fold([{ type: 'loaded', rows: [], cursor: '' }])), LEARNED_WORDS.empty)
  has(list(fold([{ type: 'failed' }])), LEARNED_WORDS.error, LEARNED_WORDS.retry)
  const partial = fold([{ type: 'failed' }], ready)
  assert.equal(partial.status, 'partial')
  has(list(partial), LEARNED_WORDS.partial, 'faq / refunds')
  has(list(ready), originText('learned'), 'run-1, run-2', 'omar', stateText('approved'))
  has(
    list(ready),
    LEARNED_WORDS.versions,
    LEARNED_WORDS.off,
    LEARNED_WORDS.undo,
    LEARNED_WORDS.more,
  )
  has(list(opened), 'Version 1: Live', LEARNED_WORDS.nobody, 'aria-expanded="true"')
  has(list(opened), LEARNED_WORDS.hideVersions)
  has(list(fold([{ type: 'versions', id }], ready)), LEARNED_WORDS.versionsLoading)
  has(list(fold([{ type: 'versionsFailed', id }], ready)), LEARNED_WORDS.versionsError)
  assert.equal(fold([{ type: 'closeVersions' }], opened).versions, undefined)
  const quiet = row(1, { evidence: [], origin: 'person', state: 'off' })
  const plain = list(fold([{ type: 'loaded', rows: [quiet], cursor: '' }]))
  has(plain, LEARNED_WORDS.noEvidence, originText('person'), stateText('off'))
  assert.ok(!plain.includes(LEARNED_WORDS.more))
  assert.equal(originText('other'), 'other')
  assert.equal(fold([{ type: 'more' }], partial).status, 'partial')
})

void test('AC-25: a list that loaded only in part leads with Partly loaded, never Not loaded', () => {
  const partial = list(fold([{ type: 'failed' }], ready))
  has(partial, `<b>${LEARNED_WORDS.partialLead}</b>`, LEARNED_WORDS.partial)
  assert.ok(!partial.includes('Not loaded'))
  has(list(fold([{ type: 'failed' }])), '<b>Not loaded.</b>', LEARNED_WORDS.error)
})

const challenge = { id: 'a'.repeat(48), url: '/console/step-up', expiresAt: '2026-11-22T09:05:00Z' }
const late = { error: 'The confirmation took too long, so nothing was changed.' }
const reply = (body: object, status = 200): Promise<Response> =>
  Promise.resolve(Response.json(body, { status }))

type Outcome = 'pass' | 'fail' | 'expired'

/** guard answers each change 401 step_up_required, then as the outcome says once the challenge comes back. */
const guard =
  (outcome: Outcome): Transport =>
  (url, init) => {
    const retried = (init?.headers as Record<string, string> | undefined)?.['Baori-Step-Up']
    if (url.endsWith('/versions')) return reply({ versions: [row(2), row(1)] })
    if (retried === undefined) return reply({ code: 'step_up_required', challenge }, 401)
    return outcome === 'expired' ? reply(late, 403) : reply({ entry: row(3, { undoOf: 2 }) })
  }

const changed = async (outcome: Outcome): Promise<LearnedState> => {
  const confirm = (): Promise<boolean> => Promise.resolve(outcome !== 'fail')
  const api = createLearningApi(stepUpTransport(guard(outcome), confirm))
  const events: LearnedEvent[] = []
  const versions = (entry: string): void => {
    events.push({ type: 'versions', id: entry })
  }
  await runChange(api, (event) => events.push(event), { id, action: 'undo', versions })
  return fold(events, ready)
}

const said =
  /role="status" aria-live="polite"[^>]*>Undone\. faq \/ refunds is back at its earlier version, live now as version 3\./u

// @obligation AC-48
void test('AC: undo behind step-up', async () => {
  const passed = await changed('pass')
  assert.equal(passed.rows[0]?.version, 3)
  assert.equal(passed.focus, focusKey(id, 'undo'))
  assert.match(list(passed), said)
  has(list(passed), `data-focus="${focusKey(id, 'undo')}"`)
  for (const outcome of ['fail', 'expired'] as const) {
    const refused = await changed(outcome)
    assert.equal(refused.rows[0]?.version, 2, `${outcome} changes nothing`)
    assert.equal(refused.versions?.id, id, `${outcome} brings the versions list back`)
    assert.equal(refused.said, '')
    has(list(refused), LEARNED_WORDS.unchanged, 'role="alert"', 'data-versions')
  }
  has(list(await changed('fail')), STEP_UP_WORDS.cancelled)
  const off = fold([{ type: 'changed', id, action: 'off', row: row(3, { state: 'off' }) }], ready)
  assert.ok(off.said.startsWith('Switched off.'))
  has(list(fold([{ type: 'changing', id, action: 'off' }], ready)), 'disabled')
})

void test('AC-47: the learning API reads pages and versions, and refuses what is not a page', async () => {
  const asked: string[] = []
  const transport: Transport = (url) => {
    asked.push(url)
    if (url.includes('set=broken')) return reply({ rows: [] })
    return url.endsWith('/versions')
      ? reply({ versions: [row(1)] })
      : reply({ entries: [row(2)], cursor: '' })
  }
  const api = createLearningApi(transport)
  assert.equal((await api.learned('', 'faq')).entries.length, 1)
  assert.equal((await api.learned('c2')).cursor, '')
  assert.equal((await api.versions('a/b')).length, 1)
  await assert.rejects(api.learned('', 'broken'), new RegExp(NOT_LEARNED))
  const pages = ['/api/learning/learned?cursor=&set=faq', '/api/learning/learned?cursor=c2']
  assert.deepEqual(asked.slice(0, 3), [...pages, '/api/learning/learned/a%2Fb/versions'])
})

const css = (): string =>
  tokensCss() +
  ['src/styles/base.css', 'src/styles/panel.css', 'src/components/learning/learning.css']
    .map((file) => readFileSync(join(packageRoot, file), 'utf8'))
    .join('\n')

let browser: Browser

before(async () => {
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const onScreen = async (
  scheme: 'light' | 'dark',
  body: string,
): Promise<{ scrolls: boolean; found: readonly string[] }> => {
  const page = await browser.newPage({ viewport: { width: 320, height: 640 }, colorScheme: scheme })
  try {
    await page.setContent(
      `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Learned</title><style>${css()}` +
        'html{color-scheme:light dark}body{margin:0;background:var(--color-background);color:var(--color-text)}' +
        `</style></head><body><main><h1>Console</h1>${body}</main></body></html>`,
    )
    const scrolls = await page.evaluate(
      () => document.documentElement.scrollWidth > document.documentElement.clientWidth,
    )
    return { scrolls, found: (await axeViolations(page)).map(({ id }) => id) }
  } finally {
    await page.close()
  }
}

void test('AC-47: at 320 CSS px the evidence and the learned list reflow and pass axe in both themes', async () => {
  const failed = fold([{ type: 'failed' }])
  const bodies = [
    `<h2>Approval</h2>${evidenceOf(card)}`,
    opened,
    initialLearned,
    failed,
    fold([{ type: 'failed' }], ready),
  ]
  for (const scheme of ['light', 'dark'] as const)
    for (const body of bodies) {
      const html = typeof body === 'string' ? body : list(body)
      assert.deepEqual(
        await onScreen(scheme, html),
        { scrolls: false, found: [] },
        `${scheme}: ${html.slice(0, 60)}`,
      )
    }
})
