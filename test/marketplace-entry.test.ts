// @obligation AC-125
import assert from 'node:assert/strict'
import { mkdtempSync, readFileSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'

import { bareRepository, gitIn } from './publish/repository.js'

type Edit = (read: (file: string) => string | undefined) => Record<string, string>
const publish = '../scripts/publish'
const { marketplaceEdit } = (await import(`${publish}/marketplace.mjs`)) as {
  marketplaceEdit: (release: {
    name: string
    version: string
    repositories: Record<string, string>
  }) => Edit
}
const { pushFiles } = (await import(`${publish}/file.mjs`)) as {
  pushFiles: (change: { remote: string; message: string; dryRun?: boolean; edit: Edit }) => string
}
const scratch = mkdtempSync(join(tmpdir(), 'marketplace-entry-'))
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

const CLAUDE = '.claude-plugin/marketplace.json'
const CODEX = '.agents/plugins/marketplace.json'
const repositories = JSON.parse(
  readFileSync(join(import.meta.dirname, '../plugins/repositories.json'), 'utf8'),
) as Record<string, string>
const release = (version: string) => marketplaceEdit({ name: 'baori', version, repositories })

/** Entries of other products, laid out by hand in ways a rewrite of the file would lose. */
const before = `{
  "name": "eliyce", "owner": {"name": "Eliyce", "plugins": ["a trap"]},
  "plugins": [
    { "name": "paqad",   "source": {"source":"github","repo":"Eliyce/x"}, "description": "a ] and a } \\" in text" },
    {
      "name": "baori",
      "description": "My words about Baori",
      "source": "./"
    },
    {"name":"egret","source":"./egret","tags":[1, 2,   3]}
  ],
    "metadata": { "plugins": [] }
}
`
const codexBefore = `{"name":"eliyce","plugins":[{"name":"egret","source":"./"},{"name":"baori","source":"./","policy":{"installation":"AVAILABLE"}}]}`
const files = { [CLAUDE]: before, [CODEX]: codexBefore }
const push = (remote: string, version: string) => ({
  remote,
  message: `baori v${version}`,
  edit: release(version),
})

void test('AC-125: only the entry of Baori changes, byte for byte, and a second run changes nothing', () => {
  const remote = bareRepository(scratch, [{ files }])
  assert.equal(
    pushFiles({ ...push(remote, '0.1.2'), dryRun: true }),
    `would change ${CLAUDE} and ${CODEX}`,
  )
  assert.equal(pushFiles(push(remote, '0.1.2')), 'pushed')
  const changed = gitIn(remote, 'show', `main:${CLAUDE}`)
  const own = before.slice(
    before.indexOf('{\n      "name": "baori"'),
    before.indexOf(',\n    {"name":"egret"'),
  )
  const [head = '', tail = ''] = before.trim().split(own)
  assert.ok(changed.startsWith(head) && changed.endsWith(tail), changed)
  assert.deepEqual(JSON.parse(changed.slice(head.length, changed.length - tail.length)), {
    name: 'baori',
    description: 'My words about Baori',
    source: { source: 'github', repo: 'baori-ai/baori-claude-plugin', ref: 'v0.1.2' },
    version: '0.1.2',
  })
  const codex = JSON.parse(gitIn(remote, 'show', `main:${CODEX}`)) as { plugins: unknown[] }
  assert.deepEqual(codex.plugins, [
    { name: 'egret', source: './' },
    {
      name: 'baori',
      source: {
        source: 'url',
        url: 'https://github.com/baori-ai/baori-openai-plugin.git',
        ref: 'v0.1.2',
      },
      policy: { installation: 'AVAILABLE' },
      version: '0.1.2',
    },
  ])
  const settled = gitIn(remote, 'rev-parse', 'main')
  assert.equal(pushFiles(push(remote, '0.1.2')), 'unchanged')
  assert.equal(gitIn(remote, 'rev-parse', 'main'), settled)
})

void test('AC-125: a missing, double or broken entry is refused, and so is an older release', () => {
  const cases: readonly [Record<string, string>, RegExp][] = [
    [{ [CLAUDE]: before }, /has no \.agents\/plugins\/marketplace\.json/u],
    [{ ...files, [CLAUDE]: '{"plugins":[]}' }, /has 0 entries named baori/u],
    [{ ...files, [CODEX]: '{"plugins":[{"name":"baori"},{"name":"baori"}]}' }, /has 2 entries/u],
    [{ ...files, [CLAUDE]: '{' }, /is not JSON/u],
    [{ ...files, [CLAUDE]: '{}' }, /has no plugins list/u],
    [
      { ...files, [CODEX]: '{"plugins":[{"name":"baori","version":"0.2.0"}]}' },
      /is at v0\.2\.0, which is newer than v0\.1\.2/u,
    ],
  ]
  for (const [held, says] of cases) {
    const remote = bareRepository(scratch, [{ files: held }])
    assert.throws(() => pushFiles(push(remote, '0.1.2')), says)
    assert.equal(gitIn(remote, 'rev-list', '--count', 'main'), '1')
  }
})

void test('AC-125: when another product pushes first, its change stays and the entry is written on top', () => {
  const remote = bareRepository(scratch, [{ files }])
  let raced = false
  const edit: Edit = (read) => {
    const text = release('0.1.2')(read)
    if (!raced) {
      raced = true
      const work = mkdtempSync(join(scratch, 'race-'))
      gitIn(work, 'clone', '--quiet', remote, '.')
      gitIn(work, 'commit', '--quiet', '--allow-empty', '-m', 'egret v2')
      gitIn(work, 'push', '--quiet', 'origin', 'main')
    }
    return text
  }
  assert.equal(pushFiles({ ...push(remote, '0.1.2'), edit }), 'pushed')
  assert.deepEqual(gitIn(remote, 'log', '--format=%s', 'main').split('\n'), [
    'baori v0.1.2',
    'egret v2',
    'a change',
  ])
})
