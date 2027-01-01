/** baori sandbox:check by the folder a session was opened in (issue 195). */
import assert from 'node:assert/strict'
import { mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { sandboxCheckCommand } from '../src/cli/ai-first/sandbox-check.js'
import { createProject } from '../src/create/create.js'
import { hostSettingsText } from '../src/sandbox/host-settings.js'
import { sandboxSettingsWriter } from '../src/sandbox/writer.js'
import { keep } from './cli-support.js'
import { draft, sandboxStarts, seams, tree } from './create/create-support.js'
import {
  existingRepo,
  newProject,
  olderProject,
  type Repo,
  teamSettings,
  withRepo,
} from './create/repo-kinds.js'

async function checkIn(folder: string) {
  const io = keep(folder)
  const code = await sandboxCheckCommand(io, sandboxSettingsWriter(sandboxStarts))
  return { code, lines: io.lines, errors: io.errors }
}

const sentence = ({ app, right }: Repo): string =>
  `The Baori app of this repository is in ${app}. To work on the agent, open ${right}; your other work here goes on as usual.`

const kinds = [
  ['a new project', newProject],
  ['a project made before this change', olderProject],
  ['an existing repository', existingRepo],
  ['an existing repository with the app below the top', () => existingRepo('services/billing')],
] as const

for (const [kind, make] of kinds) {
  void test(`AC-81: in the right folder of ${kind} the session check passes and says nothing`, () =>
    withRepo(make, async (repo) => {
      assert.deepEqual(await checkIn(repo.right), { code: 0, lines: [], errors: [] })
      repo.commit()
      assert.deepEqual(await checkIn(repo.right), { code: 0, lines: [], errors: [] })
    }))

  void test(`AC-82: in any other folder of ${kind} the session check says which folder to open and the session goes on`, () =>
    withRepo(make, async (repo) => {
      const before = tree(repo.top)
      const below = join(repo.app, 'app')
      const others = [repo.top, repo.app, below].filter((folder) => folder !== repo.right)
      for (const folder of others)
        assert.deepEqual(
          await checkIn(folder),
          { code: 0, lines: [sentence(repo)], errors: [] },
          folder,
        )
      assert.deepEqual(tree(repo.top), before)
    }))
}

const spoiled: readonly (readonly [string, (file: string) => void])[] = [
  [
    'missing',
    (file) => {
      rmSync(file)
    },
  ],
  [
    'weakened',
    (file) => {
      writeFileSync(
        file,
        hostSettingsText('claude-code').replace('"enabled": true', '"enabled": false'),
      )
    },
  ],
  [
    'emptied',
    (file) => {
      writeFileSync(file, '{}')
    },
  ],
]
for (const [how, spoil] of spoiled)
  void test(`AC-83: with the settings in agents/ ${how}, a session there is refused with the real path, and the team's file keeps every byte`, () =>
    withRepo(existingRepo, async (repo) => {
      for (const commit of [false, true]) {
        if (commit) repo.commit()
        const file = join(repo.app, '.claude', 'settings.json')
        spoil(file)
        const checked = await checkIn(repo.app)
        assert.equal(checked.code, 1)
        assert.match(checked.errors[0] ?? '', /\(sandbox_settings_unwritable\)/u)
        assert.ok(String(checked.errors[1]).includes(`git checkout -- ${file},`), checked.errors[1])
        assert.equal(readFileSync(join(repo.top, '.claude/settings.json'), 'utf8'), teamSettings)
        writeFileSync(file, hostSettingsText('claude-code'))
      }
    }))

void test('AC-83: with every settings file of agents/ gone a session there is refused, and the team at the top only hears where the app is', () =>
  withRepo(existingRepo, async (repo) => {
    for (const host of ['.claude', '.codex']) rmSync(join(repo.app, host), { recursive: true })
    assert.equal((await checkIn(repo.app)).code, 1)
    assert.deepEqual(await checkIn(repo.top), { code: 0, lines: [sentence(repo)], errors: [] })
  }))

void test('AC-83: a new project whose settings are gone or were changed past knowing is still refused at its top', () =>
  withRepo(newProject, async (repo) => {
    for (const host of ['.claude', '.codex']) rmSync(join(repo.top, host), { recursive: true })
    assert.equal((await checkIn(repo.top)).code, 1)
    await withRepo(newProject, async (kept) => {
      kept.commit()
      rmSync(join(kept.top, '.codex'), { recursive: true })
      kept.write('.claude/settings.json', '{}')
      assert.equal((await checkIn(kept.top)).code, 1)
    })
  }))

/** Adds an app in a parent folder of its own and gives its app folder. */
async function secondApp(repo: Repo): Promise<string> {
  const parent = join(repo.top, 'services', 'billing')
  await createProject(parent, draft as never, seams())
  return join(parent, 'agents')
}

void test('AC-82: two apps in one repository each have their own right folder, and the top names both', () =>
  withRepo(existingRepo, async (repo) => {
    const other = await secondApp(repo)
    assert.equal((await checkIn(other)).lines.length, 0)
    assert.equal((await checkIn(repo.app)).lines.length, 0)
    assert.deepEqual((await checkIn(repo.top)).lines, [
      sentence(repo),
      sentence({ ...repo, app: other, right: other }),
    ])
  }))

void test('AC-82: a second app beside a project with its settings at the top has its own right folder', () =>
  withRepo(newProject, async (repo) => {
    const other = await secondApp(repo)
    for (const folder of [repo.top, other])
      assert.deepEqual(await checkIn(folder), { code: 0, lines: [], errors: [] }, folder)
  }))

void test('AC-82: outside a Baori project the session check says nothing', () =>
  withRepo(newProject, async (repo) => {
    rmSync(repo.app, { recursive: true })
    mkdirSync(join(repo.top, 'src'))
    for (const folder of [repo.top, join(repo.top, 'src')])
      assert.deepEqual(await checkIn(folder), { code: 0, lines: [], errors: [] })
  }))

void test('AC-91: the settings name the plugin source that plugins/repositories.json and the plugin name', () => {
  const root = join(import.meta.dirname, '../../..')
  const named = JSON.parse(readFileSync(join(root, 'plugins/repositories.json'), 'utf8')) as Record<
    string,
    string
  >
  const settings = JSON.parse(hostSettingsText('claude-code')) as {
    extraKnownMarketplaces: { eliyce: { source: { repo: string } } }
  }
  assert.equal(settings.extraKnownMarketplaces.eliyce.source.repo, 'Eliyce/plugins')
  assert.equal(named.marketplace, 'Eliyce/plugins')
})

void test('AC-96: the settings create writes into agents/ name no writable folder outside it', () =>
  withRepo(existingRepo, (repo) => {
    const claude = JSON.parse(readFileSync(join(repo.app, '.claude/settings.json'), 'utf8')) as {
      sandbox: { filesystem: Record<string, unknown> }
      permissions: Record<string, unknown>
    }
    assert.deepEqual(Object.keys(claude.sandbox.filesystem), ['denyWrite', 'denyRead'])
    assert.deepEqual(Object.keys(claude.permissions), ['deny'])
    const codex = readFileSync(join(repo.app, '.codex/config.toml'), 'utf8')
    assert.doesNotMatch(codex, /writable_roots|\.\.\//u)
    assert.match(codex, /^sandbox_mode = "workspace-write"$/mu)
  }))
