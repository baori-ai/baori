import assert from 'node:assert/strict'
import { existsSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { main } from '../packages/baori/src/cli/main.js'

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
    assert.equal(await main(['create', 'project', '--draft', file], io), 0, io.lines.join('\n'))
    assert.ok(existsSync(join(root, 'project', 'agents', 'baori.config.ts')))
    assert.match(io.lines.join('\n'), /0 of 2 steps built and tested/u)
    const again = ioAt(root)
    assert.equal(await main(['create', 'project', '--draft', file], again), 1)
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
