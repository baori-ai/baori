import { mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { mkdtemp } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import { sandboxSettingsWriter } from '../../src/sandbox/writer.js'
import type { CreateSeams } from '../../src/seams/ai-first.js'

/** A short synthetic draft description, as the AI would write it. */
export const draft = {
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
    { id: 'find_order', title: 'Find the order', kind: 'tool' },
    { id: 'approve', title: 'A person approves', kind: 'approval' },
  ],
  connections: [{ name: 'shop', driver: '@baori/connector-shopify' }],
}

/** A scratch folder in the OS temp folder, removed by drop. */
export function scratch(prefix = 'baori-create-'): { root: string; drop: () => void } {
  const root = mkdtempSync(join(tmpdir(), prefix))
  return {
    root,
    drop: () => {
      rmSync(root, { recursive: true, force: true })
    },
  }
}

/** Writes the draft description into a folder and gives its path. */
export function draftFile(folder: string, value: unknown = draft): string {
  mkdirSync(folder, { recursive: true })
  const file = join(folder, 'draft.json')
  writeFileSync(file, JSON.stringify(value))
  return file
}

/** Every file under a folder with its bytes, sorted by path. */
export function tree(root: string): Record<string, string> {
  const found: Record<string, string> = {}
  const entries = readdirSync(root, { withFileTypes: true, recursive: true })
  for (const entry of entries.filter((item) => item.isFile())) {
    const path = join(entry.parentPath, entry.name)
    found[path.slice(root.length + 1)] = readFileSync(path, 'utf8')
  }
  return Object.fromEntries(Object.entries(found).sort(([a], [b]) => (a < b ? -1 : 1)))
}

/** The real seams, with temp folders that are recorded so a test can see they were removed. */
export function seams(temps: string[] = []): CreateSeams {
  return {
    sandbox: sandboxSettingsWriter(),
    git: { commit: () => Promise.resolve() },
    clock: () => new Date('2026-11-27T12:00:00Z'),
    tempDir: async () => {
      const made = await mkdtemp(join(tmpdir(), 'baori-create-temp-'))
      temps.push(made)
      return made
    },
  }
}
