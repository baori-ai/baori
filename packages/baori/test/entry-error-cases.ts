import type { Plan } from '@baori/contract'

import { entry, type CatalogCode } from '../src/index.js'
import { checkedEntries } from '../src/compile/entries/compile-entries.js'
import { crossCheck } from '../src/compile/entries/cross-check.js'
import { openRouteWarnings } from '../src/compile/entries/open-routes.js'
import { readEntries } from '../src/compile/entries/run-entries.js'
import { accessOf } from '../src/entries/group.js'
import { loadProject } from '../src/project/load-project.js'
import { oneStep, rootOf } from './__fixtures__/compile.js'
import { Base } from './__fixtures__/shop/base.js'

export const registers = (body: () => unknown) => async (): Promise<void> => {
  await Promise.resolve()
  body()
}

const openRoute = (open: boolean, rateLimit: string | undefined) => {
  const route = {
    kind: 'http' as const,
    agent: Base,
    open,
    group: { by: 'none', ...(rateLimit === undefined ? {} : { rateLimit }) },
  }
  return accessOf(route, 'The route')
}

const entriesOf = (entryFiles: string[] | undefined) => async () => {
  const project = await loadProject(rootOf('entries-shop'))
  return readEntries({ ...project, entryFiles })
}

export const http = {
  kind: 'http' as const,
  agent: 'alpha',
  file: 'entries/a.ts',
  auth: { kind: 'api-key' as const },
  public: false,
}

export const crossOf = (routes: object[], input?: Plan['input']) => async (): Promise<unknown> => {
  const project = await loadProject(rootOf('entries-shop'))
  const plan = {
    plan: 1 as const,
    agent: 'beta',
    version: '1.0.0',
    steps: oneStep,
    ...(input === undefined ? {} : { input }),
  }
  return crossCheck(project, { entries: 1, routes: routes as never }, new Map([['beta', plan]]))
}

/** The catalog cases of the entries API and the entries child. */
export const entryCases: readonly (readonly [CatalogCode, string, () => Promise<unknown>])[] = [
  ['entries-folder-missing', 'a declared kind with no entries folder', entriesOf(undefined)],
  ['entries-file-failed', 'an entries file that throws', entriesOf(['bad/throws.ts'])],
  ['entry-unknown-agent', 'an entry naming no agent', entriesOf(['bad/stranger.ts'])],
  ['entry-sync-ungranted', 'a sync of a set no agent grants', entriesOf(['bad/sync.ts'])],
  ['entry-later-kind', 'a chat way in', registers(() => entry(['chat'], Base))],
  [
    'entry-bad-rate-limit',
    'a rate limit per week',
    registers(() => entry.group({ rateLimit: '1/week' }, () => undefined)),
  ],
  [
    'entry-bad-group',
    'a group by oauth',
    registers(() => entry.group({ by: 'oauth' }, () => undefined)),
  ],
  [
    'entry-open-without-public',
    'a route by none with no .public()',
    registers(() => openRoute(false, undefined)),
  ],
  [
    'entry-public-rate-limit',
    'a public route with a rate limit',
    registers(() => openRoute(true, '1/sec')),
  ],
  [
    'entry-bad-schedule',
    'a schedule at hour 24',
    registers(() => entry.schedule(Base).daily().at(24)),
  ],
  [
    'invalid-entries',
    'a hand-broken entries document',
    registers(() => checkedEntries({ entries: 2 })),
  ],
  [
    'entry-undeclared-kind',
    'a route the manifest does not declare',
    crossOf([{ ...http, kind: 'schedule', address: 'hourly UTC' }]),
  ],
  [
    'entry-duplicate-path',
    'two routes on one path',
    crossOf([
      { ...http, address: '/a' },
      { ...http, address: '/a/' },
    ]),
  ],
  ['entry-reserved-path', 'a route under /api/', crossOf([{ ...http, address: '/api/x' }])],
  [
    'entry-schedule-input',
    'a schedule on required input',
    crossOf([{ ...http, kind: 'schedule', agent: 'beta', address: 'hourly UTC' }], {
      type: 'object',
      required: ['note'],
    }),
  ],
  [
    'entry-open-route-target',
    'an open route built for production',
    registers(() =>
      openRouteWarnings(
        { entries: 1, routes: [{ ...http, address: '/a', public: true }] },
        'production',
      ),
    ),
  ],
]
