import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Entries, Plan, Route } from '@baori/contract'

import { compileEntries } from '../src/compile/entries/compile-entries.js'
import { crossCheck } from '../src/compile/entries/cross-check.js'
import type { FoundRoute } from '../src/compile/entries/run-entries.js'
import { BuildError, type CatalogCode } from '../src/index.js'
import { loadProject, type Project } from '../src/project/load-project.js'
import { oneStep, rootOf } from './__fixtures__/compile.js'

const shop = (): Promise<Project> => loadProject(rootOf('entries-shop'))

const route = (extra: Partial<Route>): Route => ({
  kind: 'http',
  address: '/alpha',
  agent: 'alpha',
  file: 'entries/agents.ts',
  auth: { kind: 'api-key' },
  public: false,
  ...extra,
})

const doc = (...routes: Route[]): Entries => ({ entries: 1, routes })
const noPlans = new Map<string, Plan>()

const stops = (body: () => unknown, code: CatalogCode, words: RegExp): void => {
  assert.throws(body, (error: unknown) => {
    assert.ok(error instanceof BuildError)
    assert.equal(error.code, code)
    assert.match(error.message, words)
    return true
  })
}

const scheduled = route({
  kind: 'schedule',
  address: 'hourly UTC',
  agent: 'beta',
  file: 'entries/schedules.ts',
})

void test('AC-9: a route whose kind the manifest does not declare stops the build naming agent, kind and file', async () => {
  const project = await shop()
  stops(
    () => crossCheck(project, doc(route({ kind: 'schedule', address: 'hourly UTC' })), noPlans),
    'entry-undeclared-kind',
    /^entries\/agents.ts routes alpha by schedule, but app\/agents\/alpha\/agent.yaml does not list schedule/,
  )
})

void test('AC-10: a declared kind with no route is a warning naming agent and kind', async () => {
  const project = await shop()
  const warnings = crossCheck(project, doc(route({}), scheduled), noPlans)
  assert.deepEqual(warnings, [
    {
      file: 'app/agents/alpha/agent.yaml',
      message: 'alpha may be reached by mcp, but entries/ gives it no mcp route',
    },
  ])
})

void test('AC-12: two routes on one path stop the build naming both files, trailing slash included', async () => {
  const project = await shop()
  const other = { file: 'entries/more.ts' }
  stops(
    () => crossCheck(project, doc(route({}), route({ ...other })), noPlans),
    'entry-duplicate-path',
    /\/alpha: one in entries\/agents.ts and one in entries\/more.ts/,
  )
  stops(
    () => crossCheck(project, doc(route({}), route({ ...other, address: '/alpha/' })), noPlans),
    'entry-duplicate-path',
    /entries\/more.ts/,
  )
})

void test('AC-12: a prefix plus a path equal to a bare path in a group collide, and a bare http is /prefix/agent', async () => {
  const project = await shop()
  const found = (extra: Partial<FoundRoute>): FoundRoute => ({
    file: 'entries/agents.ts',
    kind: 'http',
    agent: 'alpha',
    cls: 'Alpha',
    open: false,
    ...extra,
  })
  const bare = found({ group: { prefix: 'support', by: 'api-key' } })
  const pathed = found({ file: 'entries/more.ts', path: '/support/alpha' })
  const entries = compileEntries(project, [bare, pathed])
  assert.deepEqual(
    entries.routes.map(({ address }) => address),
    ['/support/alpha', '/support/alpha'],
  )
  stops(
    () => crossCheck(project, entries, noPlans),
    'entry-duplicate-path',
    /entries\/agents.ts and one in entries\/more.ts|entries\/more.ts and one in entries\/agents.ts/,
  )
})

void test('FR-17: /, /api/, /assets/ and /mcp are the guard own paths', async () => {
  const project = await shop()
  for (const address of ['/', '/api/runs', '/api', '/assets/x', '/mcp', '/mcp/']) {
    stops(
      () => crossCheck(project, doc(route({ address })), noPlans),
      'entry-reserved-path',
      /keeps for itself/,
    )
  }
  assert.deepEqual(
    crossCheck(project, doc(route({ address: '/apis' }), scheduled), noPlans).length,
    1,
  )
})

void test('FR-9: a schedule on an agent whose input has required fields stops the build', async () => {
  const project = await shop()
  const plans = new Map<string, Plan>([
    [
      'beta',
      {
        plan: 1,
        agent: 'beta',
        version: '1.0.0',
        steps: oneStep,
        input: { type: 'object', required: ['note'] },
      },
    ],
  ])
  stops(() => crossCheck(project, doc(scheduled), plans), 'entry-schedule-input', /requires note/)
  const optional = new Map<string, Plan>([
    [
      'beta',
      { plan: 1, agent: 'beta', version: '1.0.0', steps: oneStep, input: { type: 'object' } },
    ],
  ])
  assert.equal(crossCheck(project, doc(route({}), scheduled), optional).length, 1)
})
