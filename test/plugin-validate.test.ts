// @obligation AC-121
import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import { cpSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, before, test } from 'node:test'

import { parse } from 'yaml'

import { build, packStandIn, pinFileOf, pinOf, repo } from './plugin-build/harness.js'

const at = '../plugins/build/validate.mjs'
const { pluginProblems } = (await import(at)) as {
  pluginProblems: (outDir: string, claude?: string) => string[]
}
const scratch = mkdtempSync(join(tmpdir(), 'plugin-validate-'))
const built = join(scratch, 'built')
const real = process.env.BAORI_PAQAD_TARBALL
after(() => {
  rmSync(scratch, { recursive: true, force: true })
})

const program = (name: string, text: string): string => {
  const file = join(scratch, name)
  writeFileSync(file, `#!/bin/sh\n${text}\n`, { mode: 0o755 })
  return file
}
const hasClaude = spawnSync('claude', ['--version']).status === 0
/** Claude Code itself where it is installed, as in the plugins job; elsewhere a program that finds nothing wrong. */
const passes = program('claude-that-passes', 'exit 0')
const claude = hasClaude ? 'claude' : passes

before(async () => {
  if (real !== undefined) {
    await build.buildPlugin({ tarball: real, outDir: built })
    return
  }
  const tarball = packStandIn(scratch)
  const pinFile = pinFileOf(scratch, pinOf(tarball))
  await build.buildPlugin({ tarball, pinFile, outDir: built, standIn: true })
})

/** A copy of the built plugins with one change in it. */
const changed = (name: string, change: (dir: string) => void): string => {
  const dir = join(scratch, name)
  cpSync(built, dir, { recursive: true })
  change(dir)
  return dir
}

void test('AC-121: the plugins of both hosts validate and carry no guard or deploy program', (t) => {
  t.diagnostic(`Claude Code: ${hasClaude ? 'its own check ran' : 'not installed here'}`)
  t.diagnostic(`Paqad: ${real === undefined ? 'the stand-in' : 'the pinned package'}`)
  assert.deepEqual(pluginProblems(built, claude), [])
  const said = spawnSync('node', [join(repo, 'scripts/plugin-validate.mjs')], { encoding: 'utf8' })
  assert.equal(said.status, 1)
})

const editJson = (file: string, change: Readonly<Record<string, unknown>>): void => {
  const value = JSON.parse(readFileSync(file, 'utf8')) as Record<string, unknown>
  writeFileSync(file, JSON.stringify({ ...value, ...change }))
}

void test('AC-121: a broken manifest, a missing file or another version fails and names the file', () => {
  const manifest = 'codex/plugin.json'
  const cases: Readonly<Record<string, [(dir: string) => void, RegExp]>> = {
    'no manifest': [
      (dir) => {
        rmSync(join(dir, manifest))
      },
      /^codex\/plugin\.json: the file is missing$/mu,
    ],
    'no JSON': [
      (dir) => {
        writeFileSync(join(dir, manifest), '{')
      },
      /^codex\/plugin\.json: it is not JSON$/mu,
    ],
    'an unknown field': [
      (dir) => {
        editJson(join(dir, manifest), { mcpServers: {} })
      },
      /mcpServers is not a field of the format/u,
    ],
    'another version': [
      (dir) => {
        editJson(join(dir, manifest), { version: '9.9.9' })
      },
      /its version is 9\.9\.9, and the baori in it is/u,
    ],
    'no marketplace entry': [
      (dir) => {
        editJson(join(dir, 'codex/.agents/plugins/marketplace.json'), { plugins: [] })
      },
      /marketplace\.json: it has no one entry for baori/u,
    ],
    'no server file': [
      (dir) => {
        rmSync(join(dir, 'codex/runtime/mcp/bin/baori-mcp.js'))
      },
      /mcp\.json: it names runtime\/mcp\/bin\/baori-mcp\.js, which is not in the plugin/u,
    ],
    'no agent': [
      (dir) => {
        editJson(join(dir, 'claude-code/.claude-plugin/plugin.json'), {
          agents: ['./agents/none.md'],
        })
      },
      /claude-code\/.*it names \.\/agents\/none\.md, which is not in the plugin/u,
    ],
  }
  for (const [name, [change, says]] of Object.entries(cases))
    assert.match(pluginProblems(changed(name, change), passes).join('\n'), says, name)
  assert.deepEqual(pluginProblems(join(scratch, 'nowhere')), [
    'claude-code: the copy was not built',
    'codex: the copy was not built',
  ])
})

void test('AC-121: what Claude Code refuses fails, and so does a Claude Code that is not there', () => {
  const refuses = program('claude-that-refuses', 'echo "name: Required"; exit 1')
  assert.match(pluginProblems(built, refuses).join('\n'), /claude plugin validate: name: Required/u)
  assert.match(pluginProblems(built, join(scratch, 'none')).join('\n'), /install Claude Code/u)
})

void test('AC-121: a guard, a deploy program or any other program inside is refused', () => {
  const dir = changed('programs', (copy) => {
    mkdirSync(join(copy, 'codex/bin'))
    writeFileSync(join(copy, 'codex/bin/guard'), 'x')
    writeFileSync(join(copy, 'codex/bin/other'), Buffer.from('7f454c4602', 'hex'))
    writeFileSync(join(copy, 'claude-code/deploy.exe'), 'MZ')
  })
  assert.deepEqual(pluginProblems(dir, passes).toSorted(), [
    'claude-code/deploy.exe: a plugin carries no program',
    'codex/bin/guard: a plugin carries no program',
    'codex/bin/other: a plugin carries no program',
  ])
})

void test('AC-121: the baori in either plugin says in one line to install baori in the project', async () => {
  for (const host of ['claude-code', 'codex']) {
    const home = join(built, host, 'runtime/baori')
    const { findGuard } = (await import(join(home, 'dist/cli/program/find.js'))) as {
      findGuard: (build: object) => Promise<string>
    }
    await assert.rejects(findGuard({}), {
      code: 'guard-not-installed',
      message:
        'The guard is not part of the Baori plugin, so this cannot run from it. Run npm install baori in your project, then run the baori command there in a terminal.',
    })
  }
})

void test('AC-121: CI builds both plugins from the pinned Paqad, validates them, and the gate waits for it', () => {
  const flow = parse(readFileSync(join(repo, '.github/workflows/checks.yml'), 'utf8')) as {
    jobs: Record<string, { needs: string[]; steps: { run?: string }[] }>
  }
  const said = (flow.jobs.plugins?.steps ?? []).map((step) => step.run ?? '').join('\n')
  assert.match(said, /npm pack "paqad-ai@\$version" --ignore-scripts/u)
  assert.match(said, /plugin-build\.mjs[^\n]+\nnode scripts\/plugin-validate\.mjs/u)
  assert.match(said, /claude-code@\d+\.\d+\.\d+/u)
  assert.ok(flow.jobs.gate?.needs.includes('plugins') === true)
})
