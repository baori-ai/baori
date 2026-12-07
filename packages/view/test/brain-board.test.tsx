import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { after, before, test } from 'node:test'
import { createElement } from 'react'
import { renderToStaticMarkup } from 'react-dom/server'

import type { Browser } from 'playwright'

import type { Board } from '../src/data/brain/board-api.js'
import type { BoardPhase } from '../src/state/brain/board-state.js'
import { BoardView } from '../src/components/brain/BoardView.js'
import { packageRoot } from './bundle-support.js'
import { tokensCss } from './tokens-support.js'
import { axeViolations, openBrowser } from './walk-support.js'

const groups = [
  'market',
  'offer',
  'customers',
  'work',
  'money',
  'people',
  'numbers',
  'rules',
] as const

const full: Board = {
  empty: false,
  groups: groups.map((group, at) => ({ group, count: at === 2 ? 2 : at === 4 ? 1 : 0 })),
  kinds: [
    {
      kind: 'signup',
      group: 'customers',
      count: 2,
      states: [
        { state: 'new', count: 1 },
        { state: 'active', count: 1 },
      ],
    },
    { kind: 'invoice', group: 'money', count: 1, states: [{ state: 'open', count: 1 }] },
  ],
  stuck: [{ id: 'thing-7', kind: 'signup', group: 'customers', state: 'new', days: 8 }],
  stuckAll: 1,
  unhandled: [{ kind: 'invoice', what: 'paid', count: 2 }],
  joinFlags: 1,
  queued: 3,
}

const boardCss = (): string =>
  readFileSync(join(packageRoot, 'src/components/brain/brain.css'), 'utf8')
const none = (): void => undefined
const html = (phase: BoardPhase): string =>
  renderToStaticMarkup(createElement(BoardView, { phase, onRetry: none }))
const ready = (board: Board): string => html({ phase: 'ready', board })

let browser: Browser

before(async () => {
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

// @obligation AC-105
void test('AC: the See board (AC-105): counts by group, kind and state with text labels', () => {
  const page = ready(full)
  for (const group of groups) assert.match(page, new RegExp(`data-group="${group}"`))
  assert.match(page, /signup: new 1, active 1/u)
  assert.match(page, /invoice: open 1/u)
  assert.match(page, /The picture by group/u)
})

// @obligation AC-105
void test('AC-105: problems are rows with a text label, the kind and the age in days', () => {
  const page = ready(full)
  assert.match(page, /data-problem="Stuck"[^>]*>.*Stuck.*signup.*thing-7, new, waiting 8 days/u)
  assert.match(
    page,
    /data-problem="No agent"[^>]*>.*No agent.*invoice.*2 happenings of paid no agent handles/u,
  )
  assert.match(page, /data-problem="Join flag"/u)
  assert.match(page, /1 thing waits for a person to join/u)
})

// @obligation AC-105
void test('AC-105: a happening shows as queued until intake files it', () => {
  assert.match(
    ready(full),
    /data-queued="3"[^>]*>.*Queued.*3 happenings queued, waiting for intake to file/u,
  )
  assert.match(ready({ ...full, queued: 0 }), /Filed.*Nothing is waiting for intake/u)
  assert.match(ready({ ...full, queued: 1 }), /1 happening queued/u)
})

// @obligation AC-105
void test('AC-105 AC-25: an empty picture shows its empty state, and loading and a quiet error show theirs', () => {
  assert.match(ready({ ...full, empty: true }), /data-empty="brain".*The picture is empty/u)
  assert.doesNotMatch(ready({ ...full, empty: true }), /data-part=/u)
  assert.match(html({ phase: 'loading' }), /data-brain-loading="yes".*Loading the picture/u)
  const failed = html({ phase: 'error', sentence: 'The guard is not answering.' })
  assert.match(
    failed,
    /role="status" data-quiet="board">.*Not loaded\..*The board could not be read.*The guard is not answering/u,
  )
  assert.doesNotMatch(failed, /role="alert"/u)
  assert.match(failed, /Try again/u)
})

// @obligation AC-105
void test('AC-105: with no problems the board says so', () => {
  const page = ready({ ...full, stuck: [], stuckAll: 0, unhandled: [], joinFlags: 0 })
  assert.match(page, /data-problems="none"/u)
  assert.doesNotMatch(ready({ ...full, stuckAll: 3 }), /undefined/u)
  assert.match(ready({ ...full, stuckAll: 3 }), /2 more stuck things are not listed/u)
})

// @obligation AC-105
void test('AC-105: nothing on the board changes the picture: it holds no form, field or action', () => {
  const page = ready(full)
  assert.doesNotMatch(page, /<(form|input|textarea|select|button|a)[\s>]/u)
  assert.doesNotMatch(page, /onclick|href=|method=/iu)
})

// @obligation AC-105
void test('AC-105: status colours come from tokens and every status has a text label', () => {
  const page = ready(full)
  const styled = page + boardCss()
  const colours = [...styled.matchAll(/var\((--[\w-]+)\)/gu)].map(([, name]) => name)
  for (const name of new Set(colours))
    assert.match(tokensCss(), new RegExp(`${String(name)}:`), `${String(name)} is a token`)
  assert.doesNotMatch(styled, /#[0-9a-f]{3,8}\b|rgb\(|hsl\(/iu)
  const labels = [...page.matchAll(/<span data-label="([^"]+)"[^>]*>([^<]+)<\/span>/gu)]
  assert.ok(labels.length >= 4)
  for (const [, name, text] of labels) assert.equal(name, text)
})

const onScreen = async (
  scheme: 'light' | 'dark',
  phase: BoardPhase,
): Promise<{ scrolls: boolean; contrast: readonly string[]; wide: readonly string[] }> => {
  const page = await browser.newPage({ viewport: { width: 320, height: 640 }, colorScheme: scheme })
  try {
    await page.setContent(
      `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>See</title><style>${tokensCss()}${boardCss()}` +
        'html{color-scheme:light dark}body{margin:0;background:var(--color-background)}</style></head>' +
        `<body><main><h1>Console</h1>${html(phase)}</main></body></html>`,
    )
    const scrolls = await page.evaluate(
      () => document.documentElement.scrollWidth > document.documentElement.clientWidth,
    )
    const wide = await page.evaluate(() =>
      [...document.querySelectorAll('body *')]
        .filter((one) => one.getBoundingClientRect().right > document.documentElement.clientWidth)
        .map((one) => one.tagName),
    )
    const found = await axeViolations(page)
    return { scrolls, contrast: found.map(({ id }) => id), wide }
  } finally {
    await page.close()
  }
}

// @obligation AC-105
void test('AC-105: at 320 CSS px the board has no sideways scroll and passes axe, including 4.5 to 1 contrast, in both themes', async () => {
  const phases: BoardPhase[] = [
    { phase: 'ready', board: full },
    { phase: 'ready', board: { ...full, empty: true } },
    { phase: 'loading' },
    { phase: 'error', sentence: 'The guard is not answering. Is baori dev still running?' },
  ]
  for (const scheme of ['light', 'dark'] as const) {
    for (const phase of phases) {
      const seen = await onScreen(scheme, phase)
      assert.deepEqual(
        seen,
        { scrolls: false, contrast: [], wide: [] },
        `${phase.phase} in ${scheme}`,
      )
    }
  }
})
