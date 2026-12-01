import assert from 'node:assert/strict'
import { spawnSync } from 'node:child_process'
import {
  cpSync,
  existsSync,
  linkSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  readdirSync,
  rmSync,
  statSync,
  writeFileSync,
} from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { test } from 'node:test'

// @ts-expect-error plain .mjs hook without types
import { notStarted, syncManagedVersion } from '../plugins/baori/hooks/bundle-version.mjs'

const HOOK = resolve('plugins/baori/hooks/bundle-version.mjs')
const STAND_IN = resolve('test/__fixtures__/paqad-package/runtime/hooks/plugin-session-start.mjs')

const sync = syncManagedVersion as (root: string, version: string) => boolean
const notStartedText = notStarted as (result: { error?: Error; signal?: string | null }) => string

const bundle = (id: string, version: string): string =>
  `schema_version: 1\ndisplay_name: Baori\nplugin_id: ${id}\nmarketplace:\n  key: eliyce\nagent_prefix: baori-\nmanaged_version: ${version}\n`

/** A temp plugin root (package.json, hook copy, stand-in session start) and a temp project. */
function setup(
  version: string,
  startScript?: string,
): { plugin: string; project: string; done: () => void } {
  const base = mkdtempSync(join(tmpdir(), 'baori-hook-'))
  const plugin = join(base, 'plugin')
  const project = join(base, 'project')
  mkdirSync(join(plugin, 'hooks'), { recursive: true })
  mkdirSync(join(plugin, 'runtime', 'hooks'), { recursive: true })
  mkdirSync(join(project, '.paqad', 'configs'), { recursive: true })
  cpSync(HOOK, join(plugin, 'hooks', 'bundle-version.mjs'))
  writeFileSync(join(plugin, 'package.json'), JSON.stringify({ name: 'paqad-ai', version }))
  if (startScript === undefined)
    cpSync(STAND_IN, join(plugin, 'runtime', 'hooks', 'plugin-session-start.mjs'))
  else writeFileSync(join(plugin, 'runtime', 'hooks', 'plugin-session-start.mjs'), startScript)
  return {
    plugin,
    project,
    done: () => {
      rmSync(base, { recursive: true, force: true })
    },
  }
}

function run(plugin: string, call: { cwd: string; input: string; args?: string[] }) {
  const { cwd, input, args = [] } = call
  return spawnSync(process.execPath, [join(plugin, 'hooks', 'bundle-version.mjs'), ...args], {
    cwd,
    input,
    encoding: 'utf8',
    env: { ...process.env, NODE_OPTIONS: '' },
  })
}

const marker = (project: string): { argv: string[]; stdin: string } =>
  JSON.parse(readFileSync(join(project, '.paqad', 'session', 'stand-in-started'), 'utf8')) as {
    argv: string[]
    stdin: string
  }

// @obligation AC-15
void test('AC-15: an older managed_version is set to the plugin version, silently, and Paqad starts with the same args and stdin', () => {
  const env = setup('1.135.0')
  try {
    const file = join(env.project, '.paqad', 'configs', 'bundle.yaml')
    writeFileSync(file, bundle('baori@eliyce', '1.134.0'))
    const payload = JSON.stringify({ cwd: env.project, session_id: 's1' })
    const out = run(env.plugin, { cwd: env.project, input: payload, args: ['codex-cli'] })
    assert.equal(out.status, 0)
    assert.equal(out.stdout, '')
    assert.equal(out.stderr, '')
    assert.equal(readFileSync(file, 'utf8'), bundle('baori@eliyce', '1.135.0'))
    assert.deepEqual(marker(env.project), { argv: ['codex-cli'], stdin: payload })
  } finally {
    env.done()
  }
})

// @obligation AC-15
void test('AC-15: a sync failure says one sentence on stderr and Paqad still starts', () => {
  const env = setup('1.135.0')
  try {
    mkdirSync(join(env.project, '.paqad', 'configs', 'bundle.yaml'))
    const payload = JSON.stringify({ cwd: env.project })
    const out = run(env.plugin, { cwd: env.project, input: payload })
    assert.equal(out.status, 0)
    assert.equal(out.stdout, '')
    assert.equal(out.stderr.trim().split('\n').length, 1)
    assert.match(out.stderr, /Baori could not update/u)
    assert.deepEqual(marker(env.project), { argv: [], stdin: payload })
  } finally {
    env.done()
  }
})

// @obligation AC-16
void test('AC-16: no bundle.yaml, or another plugin_id, writes nothing', () => {
  const env = setup('1.135.0')
  try {
    const file = join(env.project, '.paqad', 'configs', 'bundle.yaml')
    assert.equal(sync(env.project, '1.135.0'), false)
    assert.ok(!existsSync(file))
    run(env.plugin, { cwd: env.project, input: JSON.stringify({ cwd: env.project }) })
    assert.ok(!existsSync(file))
    const other = bundle('paqad@eliyce', '1.0.0')
    writeFileSync(file, other)
    assert.equal(sync(env.project, '1.135.0'), false)
    run(env.plugin, { cwd: env.project, input: '{}' })
    assert.equal(readFileSync(file, 'utf8'), other)
    assert.deepEqual(marker(env.project).argv, [])
  } finally {
    env.done()
  }
})

// @obligation AC-28
void test('AC-28: a newer managed_version is lowered to the older bundled version and Paqad still starts', () => {
  const env = setup('1.134.0')
  try {
    const file = join(env.project, '.paqad', 'configs', 'bundle.yaml')
    writeFileSync(file, bundle('baori@eliyce', '1.135.0'))
    const out = run(env.plugin, { cwd: env.project, input: '{}' })
    assert.equal(out.status, 0)
    assert.equal(readFileSync(file, 'utf8'), bundle('baori@eliyce', '1.134.0'))
    assert.equal(marker(env.project).stdin, '{}')
    assert.equal(sync(env.project, '1.134.0'), false)
  } finally {
    env.done()
  }
})

// @obligation AC-15
void test('AC-15: the exit code of Paqad session start is the hook exit code', () => {
  const env = setup('1.135.0', 'process.exit(3)\n')
  try {
    assert.equal(run(env.plugin, { cwd: env.project, input: '{}' }).status, 3)
  } finally {
    env.done()
  }
})

// @obligation AC-15
void test('AC-15: a killed Paqad session start says on stderr that checks may be off and how to fix it', () => {
  const env = setup('1.135.0', "process.kill(process.pid, 'SIGKILL')\n")
  try {
    const out = run(env.plugin, { cwd: env.project, input: '{}' })
    assert.notEqual(out.status, 0)
    assert.match(out.stderr, /stopped by SIGKILL\), so Baori's checks may be off/u)
    assert.match(out.stderr, /reinstall or update the Baori plugin/u)
    assert.equal(out.stderr.trim().split('\n').length, 1)
  } finally {
    env.done()
  }
})

// @obligation AC-15
void test('AC-15: a session start that cannot be launched is named in the same one sentence', () => {
  const text = notStartedText({ error: new Error('spawn node ENOENT'), signal: null })
  assert.match(text, /^Paqad's session start did not run \(spawn node ENOENT\)/u)
  assert.match(text, /checks may be off .*reinstall or update the Baori plugin/u)
})

// @obligation AC-15
void test('AC-15: bundle.yaml is replaced through a temp file and a rename, leaving no temp file', () => {
  const env = setup('1.135.0')
  try {
    const folder = join(env.project, '.paqad', 'configs')
    const file = join(folder, 'bundle.yaml')
    const old = bundle('baori@eliyce', '1.0.0')
    writeFileSync(file, old)
    const other = join(env.project, 'bundle-link.yaml')
    linkSync(file, other)
    assert.equal(sync(env.project, '1.135.0'), true)
    assert.equal(readFileSync(file, 'utf8'), bundle('baori@eliyce', '1.135.0'))
    assert.notEqual(statSync(file).ino, statSync(other).ino)
    assert.equal(readFileSync(other, 'utf8'), old)
    assert.deepEqual(readdirSync(folder), ['bundle.yaml'])
  } finally {
    env.done()
  }
})
