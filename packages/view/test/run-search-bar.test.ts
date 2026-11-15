import assert from 'node:assert/strict'
import { test } from 'node:test'

import { Runs } from '../src/components/rail/Runs.js'
import type { RunSearchState } from '../src/components/rail/use-run-search.js'
import { NO_FILTERS, type FoundRun } from '../src/state/search/run-search.js'
import { render } from './draw-support.js'

const noop = (): void => undefined

const failed: FoundRun = {
  id: 'run_bad',
  agent: 'refund',
  status: 'failed',
  errorCode: 'output_invalid',
  created: '2026-11-06T00:00:00Z',
  cost: { amount: 0, tokens: 0, called: false },
}

const searchOf = (change: Partial<RunSearchState> = {}): RunSearchState => ({
  filters: NO_FILTERS,
  codes: [
    { code: 'output_invalid', runs: 2, description: 'The output did not match its schema.' },
    { code: 'interrupted', runs: 1, description: 'The guard stopped under the run.' },
  ],
  next: '',
  filling: false,
  busy: false,
  cursor: '',
  setFilters: noop,
  clear: noop,
  more: noop,
  retry: noop,
  ...change,
})

const shown = (search: RunSearchState): string =>
  render(Runs, {
    agents: [{ agent: 'refund', digest: 'd', title: 'Refund' }],
    rows: [],
    runId: undefined,
    onRun: noop,
    search,
  })

void test('AC-29: the picker lists each code with its run count and catalog description', () => {
  const html = shown(searchOf())
  assert.match(
    html,
    /data-code="output_invalid"[^>]*>.*output_invalid.*2 runs.*did not match its schema/u,
  )
  assert.match(html, /data-code="interrupted"[^>]*>.*1 run<.*stopped under the run/u)
})

void test('AC-30: a picked code shows as pressed and the found rows open their run', () => {
  const html = shown(
    searchOf({ filters: { ...NO_FILTERS, code: 'output_invalid' }, found: [failed] }),
  )
  assert.match(html, /aria-pressed="true" data-code="output_invalid"/u)
  assert.match(html, /aria-pressed="false" data-code="interrupted"/u)
  assert.match(html, /data-rail="found"[^>]*>.*data-run="run_bad"/u)
  assert.match(html, /1 run found/u)
})

void test('AC-31: every filter has a visible label, in the order agent, status, error code, time', () => {
  const html = shown(searchOf())
  const order = ['>Agent<', '>Status<', '>Error code<', '>From<', '>To<'].map((label) =>
    html.indexOf(label),
  )
  assert.ok(order.every((at) => at > 0))
  assert.deepEqual(
    order,
    [...order].sort((a, b) => a - b),
  )
  assert.match(html, /for="search-agent"[^>]*>.*id="search-agent"/u)
})

void test('FR-44: with no failed runs the picker reads No error codes yet and is disabled', () => {
  assert.match(shown(searchOf({ codes: [] })), /disabled="">No error codes yet</u)
  assert.match(shown(searchOf({ codes: undefined })), /disabled="">Loading error codes</u)
})

void test('FR-42: a search with no match names its filters and offers to clear them', () => {
  const html = shown(searchOf({ filters: { ...NO_FILTERS, status: 'failed' }, found: [] }))
  assert.match(html, /No runs match status failed\..*Clear filters/u)
})

void test('FR-43: while loading the rows stay and say they are busy, and a refusal offers a retry', () => {
  const busy = shown(searchOf({ found: [failed], busy: true, next: 'c1' }))
  assert.match(busy, /data-rail="found" aria-busy="true"/u)
  assert.match(busy, /data-run="run_bad"/u)
  assert.match(busy, /disabled="">More runs/u)
  const refused = shown(searchOf({ found: [failed], problem: 'The search could not be loaded: x' }))
  assert.match(refused, /role="alert">The search could not be loaded: x.*Try again/u)
})

void test('AC-27: a search on a store still filling older runs says so', () => {
  assert.match(shown(searchOf({ found: [], filling: true })), /Older runs are still being filled/u)
  assert.doesNotMatch(shown(searchOf({ found: [] })), /still being filled/u)
})

void test('FR-45: the count of found runs is announced through a polite live region', () => {
  const html = shown(searchOf({ found: [failed], next: 'c1' }))
  assert.match(html, /role="status" aria-live="polite">1 run found, more on the next page</u)
})
