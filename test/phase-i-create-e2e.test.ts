import assert from 'node:assert/strict'
import { execFileSync } from 'node:child_process'
import { existsSync, mkdtempSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { buildGuard } from '../packages/baori/src/cli/guard-process.js'
import { createSeams } from '../packages/baori/src/cli/create/create-command.js'
import { main } from '../packages/baori/src/cli/main.js'
import { sandboxSettingsWriter } from '../packages/baori/src/sandbox/writer.js'

/** A short draft description, as the AI writes it. */
const draft = {
  schema_version: '1.0.0',
  doc_type: 'baori.draft',
  name: 'refund-helper',
  job: 'Answers refund requests and proposes a refund for a person to approve.',
  never: ['Never refund more than the order total.'],
  limit: { amount_minor: 5000, currency: 'EUR' },
  shaping: 'ask-each-time',
  case_id: 'C-01M89HTRXP29V1Q0SWGP814FR5',
  steps: [
    { id: 'read_request', title: 'Read the request', kind: 'ai' },
    { id: 'approve', title: 'A person approves', kind: 'approval' },
  ],
  connections: [{ name: 'shop', driver: '@baori/connector-shopify' }],
}

/**
 * The real create seams with the host sandbox tool answered as present, so the test runs the same on a CI runner or in
 * Docker, where no sandbox tool is installed. The gate itself still runs and still reads the written settings.
 */
const seams = {
  buildGuard,
  create: {
    ...createSeams(),
    sandbox: sandboxSettingsWriter({ platform: 'linux', run: () => ({ status: 0 }) }),
  },
}

const ioAt = (
  cwd: string,
): { cwd: string; out: (l: string) => void; err: (l: string) => void; lines: string[] } => {
  const lines: string[] = []
  return { cwd, lines, out: (l) => lines.push(l), err: (l) => lines.push(l) }
}

// @obligation AC-107
// @obligation AC-28
void test('AC-107 AC-28: baori create through main and its real seams writes the app under agents/', async () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-create-e2e-'))
  try {
    const file = join(root, 'draft.json')
    writeFileSync(file, JSON.stringify(draft))
    const io = ioAt(root)
    assert.equal(
      await main(['create', 'project', '--draft', file], io, seams),
      0,
      io.lines.join('\n'),
    )
    assert.ok(existsSync(join(root, 'project', 'agents', 'baori.config.ts')))
    assert.match(io.lines.join('\n'), /0 of 2 steps built and tested/u)
    const again = ioAt(root)
    assert.equal(await main(['create', 'project', '--draft', file], again, seams), 1)
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

void test('AC-77: baori create through main in a repository with a commit puts both settings files in agents/ and says to open it', async () => {
  const root = mkdtempSync(join(tmpdir(), 'baori-create-old-'))
  try {
    const git = (...args: string[]) =>
      execFileSync('git', [
        '-C',
        root,
        '-c',
        'user.name=t',
        '-c',
        'user.email=t@example.invalid',
        ...args,
      ])
    git('init', '-q')
    git('commit', '-q', '--allow-empty', '-m', 'first')
    const file = join(root, '.git', 'draft.json')
    writeFileSync(file, JSON.stringify(draft))
    const io = ioAt(root)
    assert.equal(await main(['create', '--draft', file], io, seams), 0, io.lines.join('\n'))
    assert.deepEqual(readdirSync(root).sort(), ['.git', '.paqad', 'agents'])
    for (const one of ['.claude/settings.json', '.codex/config.toml'])
      assert.ok(existsSync(join(root, 'agents', one)), one)
    assert.ok(
      io.lines.some((line) => line.startsWith(`Open ${join(root, 'agents')} in Claude Code`)),
    )
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
})

// @obligation AC-106
void test('AC-106: the command list names create, leave, receipt, preview and band, and each is registered', async () => {
  const io = ioAt(tmpdir())
  assert.equal(await main(['--help'], io), 1)
  const said = io.lines.join('\n')
  for (const name of ['create', 'leave', 'receipt', 'preview', 'band'])
    assert.match(said, new RegExp(`baori ${name}\\b`, 'u'), name)
  for (const name of ['create', 'leave', 'receipt', 'preview', 'band']) {
    const one = ioAt(mkdtempSync(join(tmpdir(), 'baori-cmd-')))
    try {
      await main([name, '--no-such-flag'], one)
      assert.doesNotMatch(one.lines.join('\n'), /is not a baori command/u, name)
    } finally {
      rmSync(one.cwd, { recursive: true, force: true })
    }
  }
})
