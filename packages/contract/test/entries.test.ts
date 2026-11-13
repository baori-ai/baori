import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { dirname, join } from 'node:path'
import {
  checkEntries,
  entriesFormat,
  explain,
  routeKinds,
  schemaIds,
  schemas,
} from '../src/index.js'

interface Def {
  enum?: (string | number)[]
  properties?: Record<string, Def>
  $defs?: Record<string, Def>
}

const here = dirname(fileURLToPath(import.meta.url))
const example = (): { entries: number; routes: Record<string, unknown>[] } =>
  JSON.parse(readFileSync(join(here, '..', 'examples', 'entries', 'entries.json'), 'utf8')) as {
    entries: number
    routes: Record<string, unknown>[]
  }
const defs = (): Record<string, Def> => (schemas.entries as Def).$defs ?? {}

void test('AC-14: the example entries document passes checkEntries', () => {
  const result = checkEntries(example())
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
  assert.equal(example().entries, entriesFormat)
  assert.equal(schemaIds.entries, (schemas.entries as { $id: string }).$id)
})

void test('AC-14: a hand-broken entries document fails checkEntries', () => {
  const broken = example()
  broken.routes[0] = { ...broken.routes[0], kind: 'chat' }
  assert.equal(checkEntries(broken).ok, false)
  const extra = example()
  extra.routes[1] = { ...extra.routes[1], secret: 'x' }
  assert.equal(checkEntries(extra).ok, false)
  assert.equal(checkEntries({ entries: 2, routes: [] }).ok, false)
})

const values = (pick: (route: Record<string, unknown>) => unknown): unknown[] =>
  [
    ...new Set(
      example()
        .routes.map(pick)
        .filter((v) => v !== undefined),
    ),
  ].sort()

const sorted = (list: readonly unknown[] | undefined): unknown[] => [...(list ?? [])].sort()

const field = (route: Record<string, unknown>, key: string, inner: string): unknown =>
  (route[key] as Record<string, unknown> | undefined)?.[inner]

void test('the example holds every enum value of the schema', () => {
  const kinds = defs().route?.properties?.kind?.enum
  assert.deepEqual(
    values((r) => r.kind),
    sorted(kinds),
  )
  assert.deepEqual(sorted(routeKinds), sorted(kinds))
  const auth = defs().auth?.properties?.kind?.enum
  assert.deepEqual(
    values((r) => field(r, 'auth', 'kind')),
    sorted(auth),
  )
  const per = defs().rateLimit?.properties?.per?.enum
  assert.deepEqual(
    values((r) => field(r, 'rateLimit', 'per')),
    sorted(per),
  )
})

void test('a schedule out of range is refused', () => {
  const bad = example()
  const route = bad.routes[3] ?? {}
  bad.routes[3] = { ...route, schedule: { cadence: 'daily', hour: 24, minute: 0, zone: 'UTC' } }
  assert.equal(checkEntries(bad).ok, false)
  bad.routes[3] = { ...route, schedule: { cadence: 'everyMinutes', every: 7, zone: 'UTC' } }
  assert.equal(checkEntries(bad).ok, false)
})

void test('AC-14: the calendar schedules example passes checkEntries', () => {
  const text = readFileSync(join(here, '..', 'examples', 'entries', 'schedules.json'), 'utf8')
  const result = checkEntries(JSON.parse(text))
  assert.ok(result.ok, result.ok ? '' : explain(result.problems))
})

void test('AC-7: a sync route names its knowledge set and its schedule', () => {
  const text = readFileSync(join(here, '..', 'examples', 'entries', 'schedules.json'), 'utf8')
  const document = JSON.parse(text) as { routes: Record<string, unknown>[] }
  const at = document.routes.findIndex((route) => route.kind === 'sync')
  const sync = document.routes[at] ?? {}
  assert.equal(sync.set, 'policies')
  assert.equal(checkEntries(document).ok, true)
  const unnamed = { ...sync }
  delete unnamed.set
  document.routes[at] = unnamed
  assert.equal(checkEntries(document).ok, false)
  const unscheduled = { ...sync }
  delete unscheduled.schedule
  document.routes[at] = unscheduled
  assert.equal(checkEntries(document).ok, false)
})

void test('AC-23: a webhook route with its source, signature auth and signing passes, and its fields are closed', () => {
  const document = example()
  const webhook = document.routes.find((route) => route.kind === 'webhook')
  assert.ok(webhook)
  assert.equal(checkEntries(document).ok, true)
  const leaky = example()
  const at = leaky.routes.findIndex((route) => route.kind === 'webhook')
  const signing = {
    ...(leaky.routes[at]?.signing as Record<string, unknown>),
    value: 'fake-secret',
  }
  leaky.routes[at] = { ...leaky.routes[at], signing }
  assert.equal(checkEntries(leaky).ok, false)
  const unknownScheme = example()
  const scheme = {
    ...(unknownScheme.routes[at]?.signing as Record<string, unknown>),
    scheme: 'md5',
  }
  unknownScheme.routes[at] = { ...unknownScheme.routes[at], signing: scheme }
  assert.equal(checkEntries(unknownScheme).ok, false)
})

void test('AC-25: a rate limit takes a burst of at least one and keeps count and per', () => {
  const document = example()
  document.routes[1] = { ...document.routes[1], rateLimit: { count: 60, per: 'min', burst: 0 } }
  assert.equal(checkEntries(document).ok, false)
})
