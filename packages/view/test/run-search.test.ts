import assert from 'node:assert/strict'
import { test } from 'node:test'

import { createApi } from '../src/data/api.js'
import {
  addressWith,
  codeLabel,
  costText,
  filtersOf,
  NO_FILTERS,
  queryOf,
  searching,
  withFilter,
} from '../src/state/search/run-search.js'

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

void test('AC-29: the picker lists each code with its run count', async () => {
  assert.equal(codeLabel({ code: 'budget-exceeded', runs: 3 }), 'budget-exceeded (3 runs)')
  assert.equal(codeLabel({ code: 'model-refused', runs: 1 }), 'model-refused (1 run)')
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
