import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkLearningSettings, explain, type Connections } from '@baori/contract'

import { writeConfigFiles } from '../src/cli/build/config-files.js'
import { runConfig } from '../src/compile/config/run-config.js'
import { BuildError } from '../src/errors/BuildError.js'
import { compileLearning, defineLearning, takeLearning } from '../src/learning/define-learning.js'
import { learningCodes } from '../src/learning/errors.js'
import { connectionsFile, within } from './config-support.js'

const connections: Connections = {
  format: 1,
  connections: {
    jira: { driver: 'http', settings: {}, env: [], hosts: ['acme.atlassian.net'] },
  },
}

const refused = (declared: unknown, code: string, mentions: RegExp): void => {
  assert.throws(
    () => compileLearning(declared, connections),
    (error: unknown) =>
      error instanceof BuildError &&
      (error.code as string) === code &&
      mentions.test(error.message),
  )
}

const built = (learning: string): Promise<string> =>
  within(
    {
      'app/support/agents/desk/agent.yaml': 'name: desk\nversion: 1.0.0\njob: Answer.\nrisk: low\n',
      'config/connections.ts': connectionsFile(
        "{ jira: { driver: 'http', hosts: ['acme.atlassian.net'] } }",
      ),
      'config/learning.ts': `import { defineLearning } from 'BAORI'\n\nexport const l = defineLearning(${learning})\n`,
    },
    async (root) => {
      const compiled = await runConfig(root)
      writeConfigFiles(root, compiled)
      return readFileSync(join(root, '.baori/learning.json'), 'utf8')
    },
  )

// @obligation AC-87
void test('AC: settings rights in config', async () => {
  const text = await built(
    "{ agents: ['refund', 'desk'], tickets: 'jira', zone: 'Europe/Amsterdam', tuners: ['owner', 'approver'], " +
      "surprising: { refund: { anomalyFactor: 3, signals: ['failure', 'cost-anomaly'] } } }",
  )
  const checked = checkLearningSettings(JSON.parse(text) as unknown)
  assert.ok(checked.ok, checked.ok ? '' : explain(checked.problems))
  assert.deepEqual(checked.value.agents, ['desk', 'refund'])
  assert.deepEqual(checked.value.tuners, ['approver', 'owner'])
  assert.deepEqual(checked.value.schedule, { day: 'monday', hour: 9, zone: 'Europe/Amsterdam' })
  assert.equal(checked.value.tickets, 'jira')
  assert.equal(checked.value.budgetShare, 0.1)
  assert.deepEqual(checked.value.surprising, {
    refund: { anomalyFactor: 3, signals: ['failure', 'cost-anomaly'] },
  })
})

// @obligation AC-87
void test('AC: settings rights in config, only the named roles may tune surprising', () => {
  refused(
    { surprising: { refund: { anomalyFactor: 3 } } },
    'learning-surprising-no-tuners',
    /for refund, but names no role in tuners/u,
  )
  assert.equal(
    compileLearning({ surprising: {}, tuners: [] }, connections).surprising,
    undefined,
    'no surprising setting needs no tuners',
  )
  refused(
    { tuners: ['owner'], surprising: { refund: { anomalyFactor: 1 } } },
    'learning-bad-surprising',
    /anomalyFactor above 1/u,
  )
  refused(
    { tuners: ['owner'], surprising: { refund: { signals: ['shouting'] } } },
    'learning-bad-surprising',
    /signal "shouting"/u,
  )
  refused(
    { tuners: ['owner'], surprising: { Refund: {} } },
    'learning-bad-surprising',
    /not an agent name/u,
  )
  refused(
    { tuners: ['owner'], surprising: { refund: { signals: 'failure' } } },
    'learning-bad-surprising',
    /signal/u,
  )
})

// @obligation AC-87
void test('AC: settings rights in config, tickets, agents and zone are checked', () => {
  refused({ tickets: 'github' }, 'learning-unknown-connection', /The connections are: jira/u)
  refused({ agents: 'refund' }, 'learning-bad-agents', /not a list/u)
  refused({ agents: ['Refund'] }, 'learning-bad-agents', /lower case letters/u)
  refused({ zone: 'Nowhere/Land' }, 'learning-bad-zone', /not a time zone/u)
  const defaults = compileLearning(undefined, connections)
  assert.equal(defaults.agents, 'all')
  assert.equal(defaults.tickets, null)
  assert.deepEqual(defaults.schedule, { day: 'monday', hour: 9, zone: 'UTC' })
  assert.equal(compileLearning({ agents: 'all' }, connections).agents, 'all')
  assert.deepEqual(
    [...learningCodes],
    [
      'learning-unknown-connection',
      'learning-surprising-no-tuners',
      'learning-bad-surprising',
      'learning-bad-agents',
      'learning-bad-zone',
      'learning-outside-file',
    ],
  )
})

// @obligation AC-87
void test('AC: settings rights in config, defineLearning belongs in config/learning.ts', () => {
  assert.equal(takeLearning('config/learning.ts'), undefined)
  defineLearning({ tuners: ['owner'] })
  assert.deepEqual(takeLearning('/project/config/learning.ts'), { tuners: ['owner'] })
  defineLearning({ tuners: ['owner'] })
  assert.throws(
    () => takeLearning('config/connections.ts'),
    (error: unknown) =>
      error instanceof BuildError &&
      (error.code as string) === 'learning-outside-file' &&
      error.message.includes('config/connections.ts'),
  )
})
