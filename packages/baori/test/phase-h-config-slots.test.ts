import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkBrain, checkLearningSettings, checkUsage, explain } from '@baori/contract'

import { writeConfigFiles } from '../src/cli/build/config-files.js'
import { runConfig } from '../src/compile/config/run-config.js'
import { drivers } from '../src/connections/drivers.js'
import { checkBuiltInGrants } from '../src/connectors/grants.js'
import { BuildError } from '../src/errors/BuildError.js'
import { loadProject } from '../src/project/load-project.js'
import { connectionsFile, within } from './config-support.js'

const scoutManifest = [
  'name: scout',
  'version: 1.0.0',
  'job: Learn from finished runs and propose lessons for a person to approve.',
  'risk: low',
  '',
].join('\n')

const files = (): Record<string, string> => ({
  'baori.config.ts': "export const config = { modules: ['@acme/scout'] }\n",
  'app/support/agents/desk/agent.yaml': 'name: desk\nversion: 1.0.0\njob: Answer.\nrisk: low\n',
  'config/connections.ts': connectionsFile(
    "{\n  jira: { driver: 'http', hosts: ['acme.atlassian.net'] },\n" +
      "  docs: { driver: 'http', hosts: ['docs.example'] },\n}",
  ),
  'config/learning.ts':
    "import { defineLearning } from 'BAORI'\n\n" +
    "export const l = defineLearning({ agents: ['desk'], tickets: 'jira', tuners: ['owner'] })\n",
  'config/brain.ts':
    "import { defineBrain } from 'BAORI'\n\n" +
    "export const b = defineBrain({ kinds: { signup: { group: 'customers', states: ['new', 'active'] } } })\n",
  'config/knowledge.ts':
    "import { defineKnowledgeHomes } from 'BAORI'\n\n" +
    "export const k = defineKnowledgeHomes({ playbooks: { home: 'run-database' } })\n",
  'node_modules/@acme/scout/package.json': '{ "name": "@acme/scout", "version": "0.1.0" }\n',
  'node_modules/@acme/scout/app/scout/agents/scout/agent.yaml': scoutManifest,
})

const readJson = (root: string, file: string): unknown =>
  JSON.parse(readFileSync(join(root, file), 'utf8')) as unknown

const valid = (result: { ok: boolean; problems?: { path: string; message: string }[] }): string =>
  result.ok ? '' : explain(result.problems ?? [])

// @obligation AC-9
void test('AC-9: module agents load and phase H config files compile', () =>
  within(files(), async (root) => {
    const compiled = await runConfig(root)
    writeConfigFiles(root, compiled)
    const learning = checkLearningSettings(readJson(root, '.baori/learning.json'))
    assert.ok(learning.ok, valid(learning))
    assert.deepEqual(learning.value.agents, ['desk'])
    assert.equal(learning.value.tickets, 'jira')
    const brain = checkBrain(readJson(root, '.baori/brain.json'))
    assert.ok(brain.ok, valid(brain))
    assert.equal(brain.value.kinds.signup?.stuckDays, 7)
    const usage = checkUsage(readJson(root, '.baori/usage.json'))
    assert.ok(usage.ok, valid(usage))
    assert.deepEqual(usage.value.knowledge, { playbooks: { home: 'run-database' } })
    const project = await loadProject(root, compiled.connections, compiled.project)
    assert.deepEqual(project.agents, ['desk', 'scout'])
    assert.deepEqual([...(project.readOnlyAgents ?? [])], ['scout'])
    assert.equal(project.manifest('scout').job, scoutManifest.split('\n')[2]?.slice(5))
    assert.equal(project.moduleOf('scout'), 'scout')
    assert.equal(drivers.get('baori')?.hosts, false)
  }))

// @obligation AC-9
void test('AC-9: with no learning or brain config only usage.json is written, memory in the run database', () =>
  within(
    {
      'app/support/agents/desk/agent.yaml': 'name: desk\nversion: 1.0.0\njob: Answer.\nrisk: low\n',
      'config/connections.ts': connectionsFile(
        "{ jira: { driver: 'http', hosts: ['a.example'] } }",
      ),
    },
    async (root) => {
      const compiled = await runConfig(root)
      writeConfigFiles(root, compiled)
      assert.deepEqual(readJson(root, '.baori/usage.json'), {
        format: 1,
        memory: { home: 'run-database' },
        knowledge: {},
      })
      assert.throws(() => readJson(root, '.baori/learning.json'), /ENOENT/)
      assert.throws(() => readJson(root, '.baori/brain.json'), /ENOENT/)
    },
  ))

// @obligation AC-9
void test('AC-9: a module that is not installed is named', () =>
  within(
    {
      'app/support/agents/desk/agent.yaml': 'name: desk\nversion: 1.0.0\njob: Answer.\nrisk: low\n',
    },
    (root) => {
      assert.throws(
        () => loadProject(root, undefined, { modules: ['@baori/nowhere'] }),
        /names the module @baori\/nowhere in modules, which is not installed/,
      )
      return Promise.resolve()
    },
  ))

// @obligation AC-66
void test('AC: customer agents cannot use the baori connection', () =>
  within(
    {
      ...files(),
      'app/support/agents/desk/agent.yaml':
        'name: desk\nversion: 1.0.0\njob: Answer.\nrisk: low\ntools:\n  baori/runs-signals: read\n',
      'node_modules/@acme/scout/app/scout/agents/scout/agent.yaml':
        scoutManifest + 'tools:\n  baori/runs-signals: read\n',
    },
    async (root) => {
      const compiled = await runConfig(root)
      const project = await loadProject(root, compiled.connections, compiled.project)
      const granting = (agent: string) => ({
        agent,
        file: project.manifestFile(agent),
        manifest: project.manifest(agent),
      })
      assert.throws(
        () => {
          checkBuiltInGrants(granting('desk'), compiled.connections, project.readOnlyAgents)
        },
        (error: unknown) =>
          error instanceof BuildError &&
          error.code === 'connector-builtin-customer' &&
          error.message.includes('baori/runs-signals'),
      )
      assert.doesNotThrow(() => {
        checkBuiltInGrants(granting('scout'), compiled.connections, project.readOnlyAgents)
      })
    },
  ))
