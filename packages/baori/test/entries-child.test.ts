import assert from 'node:assert/strict'
import { test } from 'node:test'

import { BuildError, type CatalogCode } from '../src/index.js'
import { compileEntries } from '../src/compile/entries/compile-entries.js'
import { readEntries } from '../src/compile/entries/run-entries.js'
import { loadProject, type Project } from '../src/project/load-project.js'
import { rootOf } from './__fixtures__/compile.js'

const shop = (): Promise<Project> => loadProject(rootOf('entries-shop'))

const stops = async (run: Promise<unknown>, code: CatalogCode, words: RegExp): Promise<void> => {
  await assert.rejects(run, (error: unknown) => {
    assert.ok(error instanceof BuildError)
    assert.equal(error.code, code)
    assert.match(error.message, words)
    return true
  })
}

void test('AC-16: every entries file runs in the sealed child, in order, test files left out', async () => {
  const project = await shop()
  assert.deepEqual(project.entryFiles, ['entries/agents.ts', 'entries/schedules.ts'])
  const routes = await readEntries(project)
  assert.deepEqual(
    routes.map(({ file, kind, agent, path, open }) => ({ file, kind, agent, path, open })),
    [
      { file: 'entries/agents.ts', kind: 'http', agent: 'alpha', path: undefined, open: false },
      { file: 'entries/agents.ts', kind: 'mcp', agent: 'alpha', path: undefined, open: false },
      {
        file: 'entries/schedules.ts',
        kind: 'schedule',
        agent: 'beta',
        path: undefined,
        open: false,
      },
    ],
  )
  assert.deepEqual(routes[0]?.group, { prefix: 'shop', by: 'api-key', rateLimit: '60/min' })
  assert.deepEqual(routes[2]?.schedule, {
    cadence: 'daily',
    hour: 6,
    minute: 0,
    zone: 'Europe/Amsterdam',
  })
})

void test('AC-16: an agent declaring a kind with no entries/ folder stops the build naming its manifest', async () => {
  const project = { ...(await shop()), entryFiles: undefined }
  await stops(
    readEntries(project),
    'entries-folder-missing',
    /alpha may be reached by http, mcp in app\/agents\/alpha\/agent.yaml/,
  )
})

void test('AC-16: an entries file that throws stops the build naming the file', async () => {
  const project = { ...(await shop()), entryFiles: ['bad/throws.ts'] }
  await stops(
    readEntries(project),
    'entries-file-failed',
    /^bad\/throws.ts stopped .*the entries file broke/,
  )
})

void test('AC-16: an entry naming no agent stops the build naming the file', async () => {
  const project = { ...(await shop()), entryFiles: ['bad/stranger.ts'] }
  await stops(
    readEntries(project),
    'entry-unknown-agent',
    /^bad\/stranger.ts registers a way into Echo/,
  )
})

void test('AC-7: entry.schedule(Policies) compiles a sync route on the same verbs, paid by the agent granted the set', async () => {
  const project = await shop()
  const granted = {
    ...project,
    entryFiles: ['bad/sync.ts'],
    manifest: (agent: string) => ({
      ...project.manifest(agent),
      ...(agent === 'beta' ? { knowledge: ['policies:read'] } : {}),
    }),
  }
  const routes = await readEntries(granted)
  assert.deepEqual(
    routes.map(({ kind, agent, set }) => ({ kind, agent, set })),
    [{ kind: 'sync', agent: 'beta', set: 'policies' }],
  )
  const [route] = compileEntries(
    granted,
    routes.map((one) => ({ ...one, file: 'entries/sync.ts' })),
  ).routes
  assert.ok(route !== undefined)
  assert.equal(route.address, 'daily at 03:00 Europe/Amsterdam')
  assert.equal(route.set, 'policies')
  assert.deepEqual(route.schedule, {
    cadence: 'daily',
    hour: 3,
    minute: 0,
    zone: 'Europe/Amsterdam',
  })
  await stops(
    readEntries({ ...project, entryFiles: ['bad/sync.ts'] }),
    'entry-sync-ungranted',
    /^bad\/sync.ts schedules a sync of the knowledge set policies/,
  )
})

void test('AC-9: an entry API refusal keeps its code and names the file', async () => {
  const project = { ...(await shop()), entryFiles: ['bad/later.ts'] }
  await stops(
    readEntries(project),
    'entry-webhook-string',
    /^In bad\/later.ts: The way in webhook:zendesk is not a way string/,
  )
})

void test('FR-1: a project with no entries/ and no declared kinds routes nothing', async () => {
  const project = await loadProject(rootOf('cli-shop'))
  assert.equal(project.entryFiles, undefined)
  assert.deepEqual(await readEntries(project), [])
})

void test('FR-13: an entries file past the time limit stops the build naming the files', async () => {
  await stops(
    readEntries(await shop(), 1),
    'entries-file-failed',
    /^entries\/agents.ts, entries\/schedules.ts stopped/,
  )
})
