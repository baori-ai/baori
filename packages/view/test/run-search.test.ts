import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { RunTable } from '../src/components/runs/RunTable.js'
import { createApi } from '../src/data/api.js'
import { rowOfFound } from '../src/state/search/run-history.js'
import {
  addressWith,
  costText,
  filterWords,
  filtersOf,
  type FoundRun,
  foundWords,
  NO_FILTERS,
  queryOf,
  runsWord,
  searching,
  withFilter,
} from '../src/state/search/run-search.js'
import { render } from './draw-support.js'

void test('AC-26: a start time says UTC, also on a phone, where the head that says it is hidden', () => {
  const css = readFileSync(join(import.meta.dirname, '../src/styles/runs.css'), 'utf8')
  const phone = css.slice(css.indexOf('@media (max-width: 40rem)'))
  assert.match(phone, /\.run-table \.run-heads \{\s*display: none;/u)
  assert.match(phone, /\.run-table \.run-when::after \{\s*content: ' UTC';/u)
})

void test('AC-32: the filters live in the page address, and the next page keeps them', () => {
  const filters = filtersOf('?code=budget-exceeded&agent=refund&from=2026-11-01T00:00:00Z&x=1')
  assert.deepEqual(filters, {
    ...NO_FILTERS,
    agent: 'refund',
    code: 'budget-exceeded',
    from: '2026-11-01T00:00:00Z',
  })
  assert.equal(queryOf(filters), 'agent=refund&code=budget-exceeded&from=2026-11-01T00%3A00%3A00Z')
  assert.equal(queryOf(filters, 'abc'), `${queryOf(filters)}&cursor=abc`)
  assert.equal(
    addressWith('?run=r1&code=x', { ...NO_FILTERS, agent: 'refund' }),
    '?run=r1&agent=refund',
  )
  assert.equal(addressWith('', NO_FILTERS), '')
  assert.equal(
    addressWith('?run=r1&code=x', { ...NO_FILTERS, agent: 'refund' }),
    '?run=r1&agent=refund',
  )
  assert.equal(addressWith('', NO_FILTERS), '')
  assert.equal(searching(NO_FILTERS), false)
  assert.equal(searching(withFilter(NO_FILTERS, 'status', 'failed')), true)
})

void test('AC-35: an unknown cost is a dash with its reason, a run with no model call is zero', () => {
  const unknown = costText({ amount: 0.2, currency: 'EUR', tokens: 9, called: true, unknown: true })
  assert.equal(unknown.text, '–')
  assert.match(unknown.reason ?? '', /no usage/u)
  assert.equal(costText({ amount: 0, tokens: 0, called: false }).text, '0.00')
  assert.equal(
    costText({ amount: 0.0035, currency: 'EUR', tokens: 9, called: true }).text,
    '0.0035 EUR',
  )
})

void test('AC-29: the picker counts the runs of each code and reads the codes list', async () => {
  assert.equal(runsWord(3), '3 runs')
  assert.equal(runsWord(1), '1 run')
  const urls: string[] = []
  const api = createApi((url) => {
    urls.push(url)
    return Promise.resolve(
      new Response(JSON.stringify({ runs: [], codes: [{ code: 'x', runs: 2 }] })),
    )
  })
  assert.deepEqual(await api.codes(), [{ code: 'x', runs: 2 }])
  assert.deepEqual((await api.search('code=x')).runs, [])
  assert.deepEqual(urls, ['/api/runs/codes', '/api/runs?code=x'])
})

void test('FR-42: a search that found nothing names its active filters in the bar order', () => {
  const filters = { ...NO_FILTERS, code: 'output_invalid', agent: 'refund', to: 'z' }
  assert.equal(filterWords(filters), 'agent refund, error code output_invalid, to z')
})

void test('FR-45: the live region says how many runs a page shows and whether more follow', () => {
  assert.equal(foundWords(1, false), '1 run found')
  assert.equal(foundWords(100, true), '100 runs found, more on the next page')
})

// @obligation AC-1501
void test('AC-1501: a found run reads its state, the field GET /api/runs returns', () => {
  const found: FoundRun = {
    id: 'run_a',
    agent: 'refund',
    state: 'completed',
    created: '2026-11-06T00:00:00Z',
    cost: { amount: 0, tokens: 0, called: false },
  }
  const html = render(RunTable, {
    label: 'Runs',
    rows: [rowOfFound(found)],
    open: undefined,
    onOpen: () => undefined,
  })
  assert.match(html, /data-state="completed"/u)
  assert.match(html, /Finished/u)
})
