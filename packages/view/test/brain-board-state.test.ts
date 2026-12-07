import assert from 'node:assert/strict'
import { test } from 'node:test'

import {
  createBoardApi,
  guardBoardApi,
  NOT_A_BOARD,
  type Board,
} from '../src/data/brain/board-api.js'
import { GuardRefusal, NO_ANSWER } from '../src/data/api.js'
import {
  ageWords,
  failureSentence,
  firstBoard,
  groupRows,
  happeningWords,
  kindsOf,
  kindWords,
  looseKinds,
  problemRows,
  queuedWords,
  reduceBoard,
  servesNoBoard,
  stuckLeftOut,
} from '../src/state/brain/board-state.js'

const board: Board = {
  empty: false,
  groups: [{ group: 'customers', count: 2 }],
  kinds: [
    { kind: 'signup', group: 'customers', count: 2, states: [{ state: 'new', count: 2 }] },
    { kind: 'stray', group: '', count: 1, states: [{ state: 'x', count: 1 }] },
  ],
  stuck: [{ id: 't1', kind: 'signup', group: 'customers', state: 'new', days: 1 }],
  stuckAll: 4,
  unhandled: [{ kind: 'invoice', what: 'paid', count: 1 }],
  joinFlags: 2,
  queued: 1,
}

// @obligation AC-105
void test('AC-105: the board state goes from loading to ready, keeps the picture on a failed read and asks again', () => {
  assert.deepEqual(firstBoard, { phase: 'loading' })
  const ready = reduceBoard(firstBoard, { type: 'loaded', board })
  assert.deepEqual(ready, { phase: 'ready', board })
  assert.equal(reduceBoard(ready, { type: 'asked' }), ready)
  assert.deepEqual(reduceBoard({ phase: 'error', sentence: 'x' }, { type: 'asked' }), firstBoard)
  assert.deepEqual(reduceBoard(ready, { type: 'failed', sentence: 'down' }), {
    phase: 'error',
    sentence: 'down',
  })
})

// @obligation AC-105
void test('AC-105: problems list stuck things with kind and age in days, then no-agent rows, then join flags', () => {
  const rows = problemRows(board)
  assert.deepEqual(
    rows.map(({ label, tone, kind }) => [label, tone, kind]),
    [
      ['Stuck', 'attention', 'signup'],
      ['No agent', 'danger', 'invoice'],
      ['Join flag', 'attention', 'things to join'],
    ],
  )
  assert.equal(rows[0]?.detail, 't1, new, waiting 1 day')
  assert.equal(rows[1]?.detail, '1 happening of paid no agent handles')
  assert.equal(rows[2]?.detail, '2 things wait for a person to join')
  assert.equal(
    problemRows({ ...board, joinFlags: 1 }).at(-1)?.detail,
    '1 thing waits for a person to join',
  )
  assert.equal(new Set(rows.map(({ key }) => key)).size, rows.length)
  assert.deepEqual(problemRows({ ...board, stuck: [], unhandled: [], joinFlags: 0 }), [])
})

// @obligation AC-105
void test('AC-105: words for age, happenings, the queue and what is left out', () => {
  assert.equal(ageWords(8), '8 days')
  assert.equal(happeningWords(0), '0 happenings')
  assert.equal(queuedWords(0), 'Nothing is waiting for intake.')
  assert.equal(queuedWords(1), '1 happening queued, waiting for intake to file.')
  assert.equal(stuckLeftOut(board), 3)
  assert.equal(stuckLeftOut({ ...board, stuckAll: 0 }), 0)
  assert.equal(groupRows(board).length, 1)
  assert.deepEqual(
    kindsOf(board, 'customers').map(({ kind }) => kind),
    ['signup'],
  )
  assert.deepEqual(
    looseKinds(board).map(({ kind }) => kind),
    ['stray'],
  )
  assert.equal(
    kindWords({
      kind: 'signup',
      group: 'customers',
      count: 2,
      states: [{ state: 'new', count: 2 }],
    }),
    'signup: new 2',
  )
  assert.equal(failureSentence(new Error('down')), 'down')
  assert.equal(failureSentence('x'), 'The Brain board could not be read.')
})

const answering = (body: object, status = 200) => {
  const urls: { url: string; method?: string }[] = []
  const api = createBoardApi((url, init) => {
    urls.push({ url, ...(init?.method === undefined ? {} : { method: init.method }) })
    return Promise.resolve(new Response(JSON.stringify(body), { status }))
  })
  return { api, urls }
}

// @obligation AC-105
void test('AC-105: the board API only reads the board and the status, and refuses an answer that is not a board', async () => {
  const { api, urls } = answering(board)
  assert.deepEqual(await api.board(), board)
  await api.status()
  assert.deepEqual(urls, [{ url: '/api/brain/board' }, { url: '/api/brain/status' }])
  await assert.rejects(answering({ ok: true }).api.board(), { message: NOT_A_BOARD })
  await assert.rejects(answering({ error: 'no key' }, 401).api.board(), { message: 'no key' })
  const down = createBoardApi(() => Promise.reject(new Error('refused')))
  await assert.rejects(down.board(), { message: NO_ANSWER })
})

// @obligation AC-105
void test('AC-105: the guard board API reads through fetch with the held key', async () => {
  const real = globalThis.fetch
  const seen: string[] = []
  globalThis.fetch = ((url: string) => {
    seen.push(url)
    return Promise.resolve(new Response(JSON.stringify(board)))
  }) as typeof fetch
  try {
    assert.deepEqual(await guardBoardApi().board(), board)
    assert.deepEqual(seen, ['/api/brain/board'])
  } finally {
    globalThis.fetch = real
  }
})

void test('AC-34: a guard with no board route or an answer that is no board leaves Stuck or unhandled out', () => {
  assert.equal(servesNoBoard(new GuardRefusal('no route', 404)), true)
  assert.equal(servesNoBoard(new Error(NOT_A_BOARD)), true)
  assert.equal(servesNoBoard(new GuardRefusal('down', 500)), false)
  assert.equal(servesNoBoard(new Error(NO_ANSWER)), false)
  assert.equal(servesNoBoard('nothing'), false)
  assert.deepEqual(reduceBoard(firstBoard, { type: 'absent' }), { phase: 'absent' })
})
