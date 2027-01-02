// @obligation AC-35
// @obligation AC-37
// @obligation AC-108
// @obligation AC-111
import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { mergeCasesDeny } from '../src/cli/ai-first/sandbox-check.js'
import { main } from '../src/cli/main.js'
import { sandboxGate } from '../src/sandbox/gate.js'
import {
  ALLOWED_HOSTS,
  CASES_DENY,
  CASES_SANDBOX_DENY,
  SET_ASIDE_PATTERN,
} from '../src/sandbox/host-settings.js'
import { type SandboxProbe, SandboxRefusal, sandboxSettingsWriter } from '../src/sandbox/writer.js'
import { gitRepo, keep } from './cli-support.js'

function scratch(): { root: string; drop: () => void } {
  const root = mkdtempSync(join(tmpdir(), 'baori-sandbox-'))
  return {
    root,
    drop: () => {
      rmSync(root, { recursive: true, force: true })
    },
  }
}

const probe = (
  platform: NodeJS.Platform,
  ran: { status: number | null; error?: Error } = { status: 0 },
): SandboxProbe => ({ platform, run: () => ran })

const enoent = Object.assign(new Error('spawn sandbox-exec ENOENT'), { code: 'ENOENT' })

interface ClaudeSettings {
  sandbox: {
    enabled: boolean
    failIfUnavailable: boolean
    allowUnsandboxedCommands: boolean
    network: { allowedDomains: string[] }
    filesystem: { denyWrite: string[]; denyRead: string[] }
  }
  permissions: { deny: string[] }
  enabledPlugins: Record<string, boolean>
}

/** The keys and tables a Codex config sets, in order; each one is in the Codex config reference. */
const codexKeys = (text: string): string[] =>
  text
    .split('\n')
    .filter((line) => line !== '' && !line.startsWith('#'))
    .map((line) => line.split(' = ')[0] ?? line)

void test('AC-37 (PI-07): the Claude Code settings set only documented sandbox keys: on, fail closed, no unsandboxed runs, no writes to .baori/set-aside', async () => {
  const dir = scratch()
  try {
    const { written } = await sandboxSettingsWriter().write(dir.root, ['claude-code', 'codex'])
    assert.deepEqual(written, ['.claude/settings.json', '.codex/config.toml'])
    const settings = JSON.parse(
      readFileSync(join(dir.root, '.claude/settings.json'), 'utf8'),
    ) as ClaudeSettings
    assert.deepEqual(Object.keys(settings.sandbox), [
      'enabled',
      'failIfUnavailable',
      'allowUnsandboxedCommands',
      'network',
      'filesystem',
    ])
    assert.equal(settings.sandbox.enabled, true)
    assert.equal(settings.sandbox.failIfUnavailable, true)
    assert.equal(settings.sandbox.allowUnsandboxedCommands, false)
    assert.deepEqual(settings.sandbox.network.allowedDomains, [...ALLOWED_HOSTS])
    assert.deepEqual(settings.sandbox.network.allowedDomains, ['registry.npmjs.org'])
    assert.deepEqual(settings.sandbox.filesystem.denyWrite, [SET_ASIDE_PATTERN])
    assert.ok(settings.permissions.deny.includes('Edit(**/.baori/set-aside)'))
    assert.ok(settings.permissions.deny.includes('Bash(git push:*)'))
    assert.deepEqual(settings.enabledPlugins, { 'baori@eliyce': true })
  } finally {
    dir.drop()
  }
})

void test('AC-37: the Codex settings keep the workspace sandbox, no network and never ask to run outside it', async () => {
  const dir = scratch()
  try {
    await sandboxSettingsWriter().write(dir.root, ['codex'])
    const text = readFileSync(join(dir.root, '.codex/config.toml'), 'utf8')
    assert.match(text, /^sandbox_mode = "workspace-write"$/m)
    assert.doesNotMatch(text, /danger-full-access/)
    assert.match(text, /^network_access = false$/m)
    assert.match(text, /^approval_policy = "never"$/m)
    assert.doesNotMatch(text, /on-request|on-failure|untrusted/)
    assert.deepEqual(codexKeys(text), [
      'sandbox_mode',
      'approval_policy',
      '[sandbox_workspace_write]',
      'network_access',
    ])
  } finally {
    dir.drop()
  }
})

void test('AC-37: the writer never overwrites a settings file and refuses with sandbox_settings_unwritable', async () => {
  const dir = scratch()
  try {
    mkdirSync(join(dir.root, '.claude'))
    writeFileSync(join(dir.root, '.claude/settings.json'), '{}')
    await assert.rejects(
      sandboxSettingsWriter().write(dir.root, ['claude-code']),
      (error: unknown) => {
        assert.ok(error instanceof SandboxRefusal)
        assert.equal(error.code, 'sandbox_settings_unwritable')
        assert.match(error.message, /already exists/)
        return true
      },
    )
    assert.equal(readFileSync(join(dir.root, '.claude/settings.json'), 'utf8'), '{}')
  } finally {
    dir.drop()
  }
})

void test('AC-35: settings that cannot be written refuse the run', async () => {
  const dir = scratch()
  try {
    writeFileSync(join(dir.root, '.claude'), 'a file where the folder goes')
    await assert.rejects(
      sandboxSettingsWriter().write(dir.root, ['claude-code']),
      /could not be written/,
    )
  } finally {
    dir.drop()
  }
})

async function written(root: string): Promise<void> {
  await sandboxSettingsWriter().write(root, ['claude-code'])
}

void test('AC-35: the check passes when the settings hold and the sandbox tool starts', async () => {
  const dir = scratch()
  try {
    await written(dir.root)
    assert.deepEqual(await sandboxSettingsWriter(probe('darwin')).check(dir.root), { ok: true })
    assert.deepEqual(await sandboxSettingsWriter(probe('linux')).check(dir.root), { ok: true })
  } finally {
    dir.drop()
  }
})

const failing: readonly [string, SandboxProbe, RegExp][] = [
  ['a missing sandbox tool', probe('darwin', { status: null, error: enoent }), /is not installed/],
  ['a sandbox tool denied permission', probe('linux', { status: 1 }), /refused permission/],
  ['a platform with no host sandbox', probe('win32'), /has no host sandbox/],
]

for (const [given, failingProbe, said] of failing)
  void test(`AC-35: ${given} stops the session before any work, with a next step and no way to turn the sandbox off`, async () => {
    const dir = scratch()
    try {
      await written(dir.root)
      const io = keep(dir.root)
      assert.equal(await sandboxGate(dir.root, sandboxSettingsWriter(failingProbe), io), 1)
      assert.equal(
        io.errors[0],
        'Baori stopped before doing any work: the sandbox cannot start (sandbox_unavailable).',
      )
      assert.match(String(io.errors[1]), said)
      assert.doesNotMatch(
        io.errors.join(' '),
        /disable|turn (it )?off|--no-sandbox|unsandboxed|dangerously/i,
      )
    } finally {
      dir.drop()
    }
  })

void test('AC-35: missing or loosened settings stop the session with sandbox_settings_unwritable', async () => {
  const dir = scratch()
  try {
    const io = keep(dir.root)
    const writer = sandboxSettingsWriter(probe('darwin'))
    assert.equal(await sandboxGate(dir.root, writer, io), 1)
    assert.match(String(io.errors[0]), /\(sandbox_settings_unwritable\)/)
    mkdirSync(join(dir.root, '.claude'))
    writeFileSync(
      join(dir.root, '.claude/settings.json'),
      JSON.stringify({ sandbox: { enabled: true, failIfUnavailable: false } }),
    )
    const checked = await writer.check(dir.root)
    assert.equal(checked.ok, false)
  } finally {
    dir.drop()
  }
})

void test('AC-35: the gate lets a session start when the sandbox can start', async () => {
  const dir = scratch()
  try {
    await written(dir.root)
    const io = keep(dir.root)
    assert.equal(await sandboxGate(dir.root, sandboxSettingsWriter(probe('darwin')), io), 0)
    assert.deepEqual(io.errors, [])
  } finally {
    dir.drop()
  }
})

void test('AC-35: the real probe answers ok or sandbox_unavailable on this machine, never anything else', async () => {
  const dir = scratch()
  try {
    await written(dir.root)
    const checked = await sandboxSettingsWriter().check(dir.root)
    assert.ok(checked.ok || checked.code === 'sandbox_unavailable')
  } finally {
    dir.drop()
  }
})

void test('AC-108: the Claude Code settings deny the AI Read, Edit and Write of saved cases and the sandbox read of .baori/cases/', async () => {
  const dir = scratch()
  try {
    await sandboxSettingsWriter().write(dir.root, ['claude-code'])
    const settings = JSON.parse(
      readFileSync(join(dir.root, '.claude/settings.json'), 'utf8'),
    ) as ClaudeSettings
    assert.deepEqual(CASES_DENY, [
      'Read(**/.baori/cases/**)',
      'Edit(**/.baori/cases/**)',
      'Write(**/.baori/cases/**)',
    ])
    for (const entry of CASES_DENY) assert.ok(settings.permissions.deny.includes(entry), entry)
    assert.deepEqual(settings.sandbox.filesystem.denyRead, [CASES_SANDBOX_DENY])
    assert.ok(CASES_SANDBOX_DENY.includes('.baori/cases/'))
  } finally {
    dir.drop()
  }
})

/** A project whose Claude Code settings hold the given text, in its own git repository. */
function withSettings(text: string): { root: string; file: string; drop: () => void } {
  const dir = scratch()
  gitRepo(dir.root)
  mkdirSync(join(dir.root, '.claude'))
  writeFileSync(join(dir.root, 'baori.config.ts'), '')
  const file = join(dir.root, '.claude', 'settings.json')
  writeFileSync(file, text)
  return { ...dir, file }
}

void test('AC-111: a settings file that is not JSON stops sandbox:check with exit 1 naming the file and the entries', async () => {
  const project = withSettings('{ not json')
  try {
    const io = keep(project.root)
    assert.equal(await main(['sandbox:check'], io), 1)
    const said = io.errors.join('\n')
    assert.ok(said.includes('.claude/settings.json'))
    for (const entry of CASES_DENY) assert.ok(said.includes(entry), entry)
    assert.equal(readFileSync(project.file, 'utf8'), '{ not json')
  } finally {
    project.drop()
  }
})

void test('AC-111: a settings file that cannot be written stops sandbox:check with 1, naming the entries', () => {
  const project = withSettings('{"permissions":{"deny":[]}}')
  try {
    const io = keep(project.root)
    const refused = (): void => {
      throw Object.assign(new Error('read-only'), { code: 'EACCES' })
    }
    assert.equal(mergeCasesDeny(project.root, io, refused), 1)
    const said = io.errors.join('\n')
    assert.ok(said.includes('cannot be written'))
    for (const entry of CASES_DENY) assert.ok(said.includes(entry), entry)
    assert.equal(readFileSync(project.file, 'utf8'), '{"permissions":{"deny":[]}}')
  } finally {
    project.drop()
  }
})
