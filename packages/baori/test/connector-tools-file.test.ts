import assert from 'node:assert/strict'
import { existsSync, readFileSync, statSync, utimesSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { checkTools, type ConnectorTools } from '@baori/contract'

import { plainOutput } from '../src/connectors/compile-tools.js'
import { main } from '../src/cli/main.js'
import { copyOf, keep } from './cli-support.js'
import {
  create,
  listed,
  search,
  trackerProject,
  type TrackerProject,
} from './connectors/support.js'

async function inTracker(settings: string, body: (project: TrackerProject) => Promise<void>) {
  const project = trackerProject(settings)
  try {
    project.fake.answers({ 'list tracker': listed(search, create) })
    await body(project)
  } finally {
    project.drop()
  }
}

const toolsOf = (root: string): ConnectorTools => {
  const checked = checkTools(JSON.parse(readFileSync(join(root, '.baori/tools.json'), 'utf8')))
  assert.ok(checked.ok)
  return checked.value
}

void test('AC-21: the build writes each pinned tool by its grant name, write unless marked read', () =>
  inTracker(`, read: ['search-issues']`, async (project) => {
    assert.equal((await project.build()).code, 0)
    const { tools } = toolsOf(project.root)
    assert.deepEqual(Object.keys(tools), ['tracker/create-issue', 'tracker/search-issues'])
    const made = tools['tracker/create-issue']
    assert.equal(made?.access, 'write')
    assert.equal(made.source, 'mcp')
    assert.equal(made.connection, 'tracker')
    assert.equal(made.name, 'create_issue')
    assert.deepEqual(made.output, plainOutput)
    const found = tools['tracker/search-issues']
    assert.equal(found?.access, 'read')
    assert.deepEqual(found.output, search.outputSchema)
    assert.match(project.pin() ?? '', new RegExp(found.hash))
  }))

void test('AC-21: a read mark for a name the pin does not hold stops the build, naming the tool', () =>
  inTracker(`, read: ['delete-issue']`, async (project) => {
    const { code, err } = await project.build()
    assert.equal(code, 1)
    assert.equal(
      err,
      'Connection tracker marks the tool delete-issue read in config/connections.ts, but its ' +
        'pinned tool list holds no tool of that name. It holds create-issue, search-issues. Fix ' +
        'the name in the read list, or remove it.',
    )
    assert.equal(existsSync(join(project.root, '.baori/tools.json')), false)
  }))

void test('the tools file is written only when its text changed, and holds no key', () =>
  inTracker('', async (project) => {
    await project.build()
    const file = join(project.root, '.baori/tools.json')
    const old = new Date(2020, 0, 1)
    utimesSync(file, old, old)
    await project.build()
    assert.equal(statSync(file).mtimeMs, old.getTime())
    assert.equal(readFileSync(file, 'utf8').includes('fake-key'), false)
    project.fake.answers({ 'list tracker': listed(search) })
    await project.run('connections:accept', 'tracker')
    await project.build()
    assert.notEqual(statSync(file).mtimeMs, old.getTime())
    assert.deepEqual(Object.keys(toolsOf(project.root).tools), ['tracker/search-issues'])
  }))

void test('a project with no connector tool gets no tools file', async () => {
  const copy = copyOf('cli-shop')
  try {
    assert.equal(await main(['build'], keep(copy.root)), 0)
    assert.equal(existsSync(join(copy.root, '.baori/tools.json')), false)
  } finally {
    copy.drop()
  }
})
