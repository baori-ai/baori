import { mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { mkdtemp } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import { sandboxSettingsWriter, type SandboxProbe } from '../../src/sandbox/writer.js'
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

/** Every file create writes for that draft in a new project. */
export const listed = [
  '.claude/settings.json',
  '.codex/config.toml',
  '.paqad/configs/bundle.yaml',
  '.paqad/configs/models.yaml',
  '.paqad/configs/paqad.yaml',
  '.paqad/project-profile.yaml',
  'agents/.baori/draft.json',
  'agents/.baori/step-tests.json',
  'agents/.gitattributes',
  'agents/.gitignore',
  'agents/AGENTS.md',
  'agents/CLAUDE.md',
  'agents/app/refund-helper/agents/refund-helper/RefundHelper.ts',
  'agents/app/refund-helper/agents/refund-helper/agent.yaml',
  'agents/app/refund-helper/steps/Approve.ts',
  'agents/app/refund-helper/steps/FindOrder.ts',
  'agents/app/refund-helper/steps/ReadRequest.ts',
  'agents/baori.config.ts',
  'agents/config/connections.ts',
  'agents/entries/agents.ts',
  'agents/package.json',
  'agents/tsconfig.json',
]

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

/** Settings that keep git from tidying a repository in the background after a commit, while a test reads it. */
export const quietGit = ['-c', 'maintenance.auto=false', '-c', 'gc.auto=0']

/** Every file under a folder with its bytes, sorted by path. With `git: false` the top .git/ is not even opened. */
export function tree(root: string, { git = true } = {}): Record<string, string> {
  const found: Record<string, string> = {}
  const tops = readdirSync(root, { withFileTypes: true }).filter(
    (top) => git || top.name !== '.git',
  )
  const entries = tops.flatMap((top) =>
    top.isDirectory()
      ? readdirSync(join(root, top.name), { withFileTypes: true, recursive: true })
      : [top],
  )
  for (const entry of entries.filter((item) => item.isFile())) {
    const path = join(entry.parentPath, entry.name)
    found[path.slice(root.length + 1)] = readFileSync(path, 'utf8')
  }
  return Object.fromEntries(Object.entries(found).sort(([a], [b]) => (a < b ? -1 : 1)))
}

/**
 * A host whose sandbox tool starts, so a create test does not depend on the machine it runs on (a CI runner has no
 * bwrap). The settings check stays real; the refusal itself is proven with a missing tool in docker-pass-create.
 */
export const sandboxStarts: SandboxProbe = { platform: 'linux', run: () => ({ status: 0 }) }

/** The real seams but the host sandbox tool, with temp folders recorded so a test can see they were removed. */
export function seams(temps: string[] = []): CreateSeams {
  return {
    sandbox: sandboxSettingsWriter(sandboxStarts),
    git: { commit: () => Promise.resolve() },
    clock: () => new Date('2026-11-27T12:00:00Z'),
    tempDir: async () => {
      const made = await mkdtemp(join(tmpdir(), 'baori-create-temp-'))
      temps.push(made)
      return made
    },
  }
}
