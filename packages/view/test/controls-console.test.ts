import assert from 'node:assert/strict'
import { globSync, readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { controlTable, type Controls } from '@baori/contract'

import { createControlsApi, guardControls, NOT_CONTROLS } from '../src/data/controls-api.js'
import { GuardRefusal } from '../src/data/api.js'
import {
  asksConfirm,
  cardRows,
  CONTROL_CARDS,
  offered,
  stateCard,
  guardStateWords,
  bannerOf,
  cleanReason,
  moveName,
  movesFrom,
  offersRelease,
  REASON_LIMIT,
  rowWords,
  UNKNOWN,
} from '../src/state/controls/controls.js'

const read = (state: Controls['state'], more: Partial<Controls> = {}): Controls => ({
  state,
  table: controlTable,
  ...more,
})

void test('AC-38: the banner names the state, who, when, the reason and the B7 row', () => {
  const stop = bannerOf(
    read({
      action: 'stop',
      revision: 2,
      who: 'ops',
      at: '2026-11-18T12:00:00Z',
      reason: 'a deploy',
    }),
  )
  assert.equal(stop.tone, 'attention')
  assert.deepEqual(stop.lines, [
    'Stop is in force, applied by ops at 2026-11-18T12:00:00Z.',
    'Reason: a deploy',
    'New runs: Refused',
    'Running work: Stops at the next checkpoint',
    'Parked runs: Cancelled, with a reason',
    'Schedules: Off',
    'Tickets that arrive: Refused',
  ])
  assert.equal(bannerOf(read({ action: 'emergencyStop', revision: 3 })).tone, 'danger')
  assert.equal(bannerOf(read({ action: 'pause', revision: 1 })).lines[0], 'Pause is in force.')
  assert.deepEqual(bannerOf(read({ action: 'none', revision: 0 })).lines, [
    'No control is in force.',
  ])
})

void test('AC-38: when GET /api/controls fails the banner says the state is unknown, never none', () => {
  assert.deepEqual(bannerOf(undefined), { tone: 'attention', lines: [UNKNOWN] })
})

void test('AC-39: only the moves allowed from the state in force are offered', () => {
  assert.deepEqual(movesFrom('none'), ['pause', 'stop', 'emergencyStop'])
  assert.deepEqual(movesFrom('pause'), ['unpause', 'stop', 'emergencyStop'])
  assert.deepEqual(movesFrom('stop'), ['undoStop', 'emergencyStop'])
  assert.deepEqual(movesFrom('emergencyStop'), ['undoEmergencyStop'])
  assert.deepEqual(movesFrom(undefined), [])
  assert.ok(asksConfirm('stop') && asksConfirm('emergencyStop'))
  assert.ok(!asksConfirm('pause') && !asksConfirm('undoStop'))
  assert.equal(moveName('undoEmergencyStop'), 'Undo emergency stop')
  assert.equal(moveName('emergencyStop'), 'Emergency stop')
  assert.equal(moveName('unpause', { columns: [], rows: [] }), 'unpause')
  assert.deepEqual(rowWords('none'), [])
})

void test('AC-35: a reason is kept as plain text without control characters, at most 500 characters', () => {
  assert.equal(cleanReason(' <b>bad</b>\u0007 deploy\n'), '<b>bad</b> deploy')
  assert.equal(cleanReason('x'.repeat(600)).length, REASON_LIMIT)
})

void test('AC-30: the held runs screen opens once Emergency stop is undone and runs are held', () => {
  const held = [{ id: 'run_1', agent: 'refund', status: 'held' as const }]
  assert.ok(offersRelease(read({ action: 'none', revision: 4 }, { heldRuns: held })))
  assert.ok(!offersRelease(read({ action: 'emergencyStop', revision: 3 }, { heldRuns: held })))
  assert.ok(!offersRelease(read({ action: 'none', revision: 4 })))
  assert.ok(!offersRelease(undefined))
})

void test('AC-39: the controls API posts each move with its revision and gives a refusal as a GuardRefusal', async () => {
  const calls: { url: string; body: unknown }[] = []
  const api = createControlsApi((url, init) => {
    calls.push({
      url,
      body: init?.body === undefined ? undefined : JSON.parse(init.body as string),
    })
    if (url.endsWith('/stop')) {
      const refusal = { error: 'Emergency stop is in force, so Stop cannot be applied.' }
      return Promise.resolve(new Response(JSON.stringify(refusal), { status: 409 }))
    }
    const answer = { state: { action: 'pause', revision: 1 }, table: controlTable }
    return Promise.resolve(new Response(JSON.stringify(answer), { status: 200 }))
  })
  assert.equal((await api.read()).state.action, 'pause')
  assert.equal((await api.apply('pause', { revision: 0, reason: 'a deploy' })).action, 'pause')
  await api.held('release', { runs: ['run_1'] })
  await assert.rejects(api.apply('stop', {}), (error: unknown) => {
    assert.ok(error instanceof GuardRefusal)
    assert.match(error.message, /Emergency stop is in force/)
    return true
  })
  assert.deepEqual(
    calls.map(({ url }) => url),
    ['/api/controls', '/api/controls/pause', '/api/controls/held/release', '/api/controls/stop'],
  )
  assert.deepEqual(calls[1]?.body, { revision: 0, reason: 'a deploy' })
  assert.equal(typeof guardControls().read, 'function')
})

void test('AC-38: an answer that is not the control state leaves it unknown', async () => {
  const api = createControlsApi(() =>
    Promise.resolve(new Response(JSON.stringify({ run: { id: 'r' } }), { status: 200 })),
  )
  await assert.rejects(api.read(), new RegExp(NOT_CONTROLS))
})

void test('AC-38: the guard controls of the page read through the page fetch', async (t) => {
  const answer = { state: { action: 'none', revision: 0 }, table: { columns: [], rows: [] } }
  t.mock.method(globalThis, 'fetch', () =>
    Promise.resolve(new Response(JSON.stringify(answer), { status: 200 })),
  )
  const read = await guardControls().read()
  assert.equal(read.state.action, 'none')
})

void test('AC-3 FR-2: the guard state words for each control, and unknown when the read failed', () => {
  assert.deepEqual(guardStateWords(read({ action: 'none', revision: 0 })), {
    words: 'All agents running',
    icon: 'play',
    action: 'none',
  })
  assert.equal(guardStateWords(read({ action: 'pause', revision: 1 })).words, 'Paused')
  assert.equal(guardStateWords(read({ action: 'stop', revision: 1 })).words, 'Stopped')
  assert.equal(
    guardStateWords(read({ action: 'emergencyStop', revision: 1 })).words,
    'Emergency stop',
  )
  assert.deepEqual(guardStateWords(undefined), { words: UNKNOWN, icon: 'alert', action: 'unknown' })
})

void test('AC-29 FR-7: a control card shows the B7 cells for new runs, running work and parked runs', () => {
  assert.deepEqual(cardRows('stop'), [
    { name: 'New runs', cell: 'Refused' },
    { name: 'Running work', cell: 'Stops at the next checkpoint' },
    { name: 'Parked runs', cell: 'Cancelled, with a reason' },
  ])
  assert.equal(cardRows('pause').length, 3)
  assert.deepEqual(cardRows('none'), [])
})

void test('AC-28 FR-7: the state card says everything is normal, or names the control with who, when, reason and undo', () => {
  assert.deepEqual(stateCard(read({ action: 'none', revision: 0 })), {
    state: 'none',
    title: 'Everything is running normally',
    lines: ['No control is in force. Agents start runs and finish them by themselves.'],
    undo: undefined,
  })
  const stop = stateCard(
    read({ action: 'stop', revision: 2, who: 'ops', at: '2026-11-18T12:00:00Z', reason: 'leak' }),
  )
  assert.equal(stop.title, 'Agents are stopped')
  assert.equal(stop.lines[0], 'Stop is in force, applied by ops at 2026-11-18T12:00:00Z.')
  assert.equal(stop.lines[1], 'Reason: leak')
  assert.equal(stop.undo, 'undoStop')
  assert.equal(stateCard(read({ action: 'pause', revision: 1 })).undo, 'unpause')
  assert.equal(stateCard(read({ action: 'emergencyStop', revision: 1 })).undo, 'undoEmergencyStop')
  assert.deepEqual(stateCard(undefined), {
    state: 'unknown',
    title: 'Not known',
    lines: [UNKNOWN],
    undo: undefined,
  })
})

void test('AC-29 FR-7: the three cards stand Pause, Stop, Emergency stop, offered only as the state in force allows', () => {
  assert.deepEqual(
    CONTROL_CARDS.map(({ move }) => move),
    ['pause', 'stop', 'emergencyStop'],
  )
  assert.ok(CONTROL_CARDS.every(({ what }) => what.endsWith('.')))
  const none = read({ action: 'none', revision: 0 })
  assert.ok(CONTROL_CARDS.every(({ move }) => offered(none, move)))
  const stopped = read({ action: 'stop', revision: 1 })
  assert.equal(offered(stopped, 'pause'), false)
  assert.equal(offered(stopped, 'emergencyStop'), true)
  assert.equal(offered(undefined, 'pause'), false)
})

void test('AC-37: the Emergency stop card and its table both say running work stops at its next checkpoint, and nothing in the view says mid-step', () => {
  const card = CONTROL_CARDS.find(({ move }) => move === 'emergencyStop')
  assert.match(card?.what ?? '', /running work stops at its next checkpoint/u)
  const row = cardRows('emergencyStop').find(({ name }) => name === 'Running work')
  assert.equal(row?.cell, 'Stops at the next checkpoint')
  const src = join(import.meta.dirname, '../src')
  const files = globSync('**/*.{ts,tsx,css,html}', { cwd: src })
  assert.ok(files.includes(join('state', 'controls', 'controls.ts')))
  for (const file of files)
    assert.doesNotMatch(readFileSync(join(src, file), 'utf8'), /even\s+mid-step/iu, file)
})
