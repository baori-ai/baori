import assert from 'node:assert/strict'
import { test } from 'node:test'

import type { Connections } from '@baori/contract'

import { BuildError } from '../src/index.js'
import { routeOf } from '../src/compile/entries/compile-entries.js'
import { loadProject } from '../src/project/load-project.js'
import { rootOf } from './__fixtures__/compile.js'

const teams: Connections = {
  format: 1,
  connections: {
    teams: {
      driver: 'teams',
      settings: {},
      env: [],
      signing: { scheme: 'teams', secret: 'TEAMS_APP_ID', deliveryId: { header: 'X-Request-Id' } },
    },
  },
}

void test('AC-37: a webhook route signed with a Teams connection stops the build, naming why', async () => {
  const project = { ...(await loadProject(rootOf('entries-shop'))), connections: teams }
  const found = {
    kind: 'webhook' as const,
    source: 'teams',
    agent: 'alpha',
    file: 'entries/a.ts',
    cls: 'Alpha',
    open: false,
    signedWith: 'teams',
  }
  assert.throws(
    () => routeOf(project, found),
    (error: unknown) =>
      error instanceof BuildError &&
      error.code === 'entry-webhook-connection' &&
      error.message.includes('signs approval answers only'),
  )
})
