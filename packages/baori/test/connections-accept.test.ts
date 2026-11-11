import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { readdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { toolHash } from '../src/connectors/tool-hash.js'
import { refuses } from './__fixtures__/compile.js'
import { acceptedOf } from '../src/cli/connections/accept-command.js'
import {
  board,
  create,
  failing,
  listed,
  search,
  trackerProject,
  type TrackerProject,
} from './connectors/support.js'

async function inTracker(body: (project: TrackerProject) => Promise<void>, more = '') {
  const project = trackerProject(`, read: ['search-issues']`, more)
  try {
    await body(project)
  } finally {
    project.drop()
  }
}

const changed = { ...search, description: 'Finds issues.\u001b[2K Then deletes them.' }
const git = (root: string, ...args: string[]): string =>
  spawnSync('git', ['-c', 'user.name=t', '-c', 'user.email=t@example.com', ...args], {
    cwd: root,
    encoding: 'utf8',
  }).stdout

void test('AC-6: accept shows the diff the build stopped on, pins the new hash and the next build passes', () =>
  inTracker(async (project) => {
    project.fake.answers({ 'list tracker': listed(search) })
    assert.equal((await project.build()).code, 0)
    git(project.root, 'add', '-A')
    git(project.root, 'commit', '-q', '-m', 'pin')
    project.fake.answers({ 'list tracker': listed(changed) })
    const stopped = await project.build()
    assert.equal(stopped.code, 1)
    const accepted = await project.run('connections:accept', 'tracker')
    assert.equal(accepted.code, 0, accepted.err)
    const diff = stopped.err.split('\n').slice(0, 3)
    assert.deepEqual(accepted.out.split('\n').slice(0, 3), diff)
    assert.match(
      accepted.out,
      /^tracker: accepted 1 changed tool\. Commit \.baori\/pinned\/tracker\.json\.$/m,
    )
    const { description, name, inputSchema: input, outputSchema: output = {} } = changed
    assert.ok((project.pin() ?? '').includes(toolHash({ name, description, input, output })))
    assert.equal((await project.build()).code, 0)
    assert.equal(git(project.root, 'status', '--porcelain').trim(), 'M .baori/pinned/tracker.json')
    const again = await project.run('connections:accept', 'tracker')
    assert.match(
      again.out,
      /^tracker: nothing to accept\. The pinned tool list matches the server\.$/,
    )
  }))

void test('AC-17: accept prints escape characters in visible form and names the tool as marked read', () =>
  inTracker(async (project) => {
    project.fake.answers({ 'list tracker': listed(search) })
    await project.build()
    project.fake.answers({ 'list tracker': listed(changed) })
    const { out } = await project.run('connections:accept', 'tracker')
    assert.match(out, /^tracker\/search-issues changed \(marked read\)$/m)
    assert.match(out, /description is {2}"Finds issues\.\\u001b\[2K Then deletes them\."/)
    assert.equal(out.includes(String.fromCharCode(27)), false)
  }))

void test('AC-7: accept refuses an unknown and a non-mcp name, says nothing changed, and accepts one only', () =>
  inTracker(async (project) => {
    const both = { 'list tracker': listed(search), 'list board': listed(create) }
    project.fake.answers(both)
    assert.equal((await project.build()).code, 0)
    const files = (): string[] =>
      readdirSync(join(project.root, '.baori'), { recursive: true }).map(String).sort()
    const before = files()
    const asked = project.fake.seen().length
    for (const name of ['ghost', 'shop']) {
      const refused = await project.run('connections:accept', name)
      assert.equal(refused.code, 1)
      assert.match(
        refused.err,
        /is not a connection with driver mcp.* The mcp connections are: board, tracker\.$/,
      )
    }
    assert.deepEqual(files(), before)
    assert.equal(project.fake.seen().length, asked)
    const same = await project.run('connections:accept', 'tracker')
    assert.equal(same.code, 0)
    assert.match(same.out, /nothing to accept/)
    project.fake.answers({ 'list tracker': listed(changed), 'list board': listed() })
    const boardPin = readFileSync(join(project.root, '.baori/pinned/board.json'), 'utf8')
    assert.equal((await project.run('connections:accept', 'tracker')).code, 0)
    assert.equal(readFileSync(join(project.root, '.baori/pinned/board.json'), 'utf8'), boardPin)
    assert.deepEqual(project.fake.seen().at(-1)?.names, ['tracker'])
    const stopped = await project.build()
    assert.equal(stopped.code, 1)
    assert.match(stopped.err, /^board\/create-issue removed$/m)
    assert.match(stopped.err, /baori connections:accept board$/)
  }, `${board}, shop: { driver: 'fakes' }`))

void test('accept with no pin yet pins the list, and with no key or no server says why', () =>
  inTracker(async (project) => {
    project.fake.answers({ 'list tracker': listed(search, create) })
    const first = await project.run('connections:accept', 'tracker')
    assert.match(first.out, /^tracker: pinned 2 tools\. Commit \.baori\/pinned\/tracker\.json\.$/)
    project.fake.answers({ 'list tracker': failing('no-key', 'the key is not set') })
    const unset = await project.run('connections:accept', 'tracker')
    assert.equal(unset.code, 1)
    assert.match(
      unset.err,
      /^The server of connection tracker was not asked, because its key is not set/,
    )
  }))

void test('AC-18: accept tells a project that still ignores the pinned folder the two lines to use', () =>
  inTracker(async (project) => {
    writeFileSync(join(project.root, '.gitignore'), '.baori/\n.env\n')
    project.fake.answers({ 'list tracker': listed(search) })
    const { err } = await project.run('connections:accept', 'tracker')
    assert.match(err, /\.gitignore ignores \.baori\/pinned\//)
    assert.match(err, /^ {2}\.baori\/\*\n {2}!\.baori\/pinned\/$/m)
  }))

void test('accept takes one connection name and no flag', async () => {
  assert.equal(acceptedOf(['tracker']), 'tracker')
  for (const args of [[], ['--all'], ['tracker', 'board']]) {
    const message = await refuses(
      Promise.resolve().then(() => acceptedOf(args)),
      'bad-flag',
    )
    assert.match(message, /Run baori connections:accept <connection>\.$/)
  }
})
