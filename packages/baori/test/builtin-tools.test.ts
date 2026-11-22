import assert from 'node:assert/strict'
import { mkdirSync, symlinkSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { connectionsFile, within } from './config-support.js'
import { builtinTools, committedToolsOf } from '../src/connectors/builtin/builtin-tools.js'
import { loadProject } from '../src/project/load-project.js'
import { runConfig } from '../src/compile/config/run-config.js'

const tool = {
  source: 'package',
  access: 'read',
  name: 'picture-read',
  description: 'Reads the picture.',
  input: { type: 'object' },
  output: { type: 'object' },
  hash: `sha256:${'1'.repeat(64)}`,
}

const files = (connection: string): Record<string, string> => ({
  'baori.config.ts': "export const config = { modules: ['@baori/vendored'] }\n",
  'app/support/agents/desk/agent.yaml': 'name: desk\nversion: 1.0.0\njob: Answer.\nrisk: low\n',
  'config/connections.ts': connectionsFile(`{ ${connection}: { driver: 'baori' } }`),
  'vendor/package.json': '{ "name": "@baori/vendored", "version": "0.1.0", "type": "module" }\n',
  'vendor/app/support/agents/helper/agent.yaml':
    'name: helper\nversion: 1.0.0\njob: Help.\nrisk: low\n',
  'vendor/baori-tools.json': JSON.stringify({ tools: { 'picture-read': tool } }),
})

const linked = (root: string): void => {
  mkdirSync(join(root, 'node_modules/@baori'), { recursive: true })
  symlinkSync(join(root, 'vendor'), join(root, 'node_modules/@baori/vendored'), 'dir')
}

// @obligation AC-66
void test('AC: a module package gives the tools of the built-in connection under the name the project chose', () =>
  within(files('brain'), async (root) => {
    linked(root)
    const config = await runConfig(root)
    const project = await loadProject(root, config.connections, config.project)
    const table = committedToolsOf(project, config.connections)
    assert.deepEqual(Object.keys(table.tools), ['brain/picture-read'])
    const held = table.tools['brain/picture-read']
    assert.ok(held)
    assert.equal(held.connection, 'brain')
    assert.equal(held.access, 'read')
  }))

void test('AC: a project with no built-in connection gets none of a module package tools', () =>
  within({ ...files('brain'), 'config/connections.ts': connectionsFile('{}') }, async (root) => {
    linked(root)
    const config = await runConfig(root)
    assert.deepEqual(builtinTools(root, config.connections, ['@baori/vendored']), [])
  }))
