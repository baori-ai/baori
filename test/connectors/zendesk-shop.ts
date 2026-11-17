import { spawnSync } from 'node:child_process'
import { readdirSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'

import { connectorAnswer, useAnswers } from '../../packages/baori/src/connectors/fakes/answer.js'
import { setToolTable } from '../../packages/baori/src/connectors/tool-table.js'
import { compiledTools } from '../../packages/baori/src/connectors/tools-file.js'
import { bin, shopCopy } from '../cli-harness.js'

/** Values planted in the environment of a build and a doctor run, which no output may name. */
export const planted = {
  ZENDESK_CLIENT_ID: 'planted-zendesk-client-id-7f3a',
  ZENDESK_CLIENT_SECRET: 'planted-zendesk-client-secret-9c1e',
  ZENDESK_WEBHOOK_SECRET: 'planted-zendesk-webhook-secret-4b8d',
}

/** A copy of an example, Acme Shop by default, built with the planted values, and what the build printed. */
export interface BuiltShop {
  readonly root: string
  readonly printed: string
  readonly drop: () => void
}

export function builtShop(copy: () => string = shopCopy): BuiltShop {
  const root = copy()
  const env = { ...process.env, ...planted }
  const run = spawnSync(process.execPath, [bin, 'build'], { cwd: root, encoding: 'utf8', env })
  if (run.status !== 0) throw new Error(`the Acme Shop build failed: ${run.stderr}`)
  return {
    root,
    printed: run.stdout + run.stderr,
    drop: () => {
      rmSync(root, { recursive: true, force: true })
    },
  }
}

/** Every file a build wrote under .baori, read as text. */
export function builtText(root: string): string {
  const read = (folder: string): string[] =>
    readdirSync(folder).flatMap((name) => {
      const path = join(folder, name)
      return statSync(path).isDirectory() ? read(path) : [readFileSync(path, 'utf8')]
    })
  return read(join(root, '.baori')).join('\n')
}

/** What baori doctor prints in the project with the given .env and no other environment. */
export function doctorOf(root: string, dotenv: string): { status: number | null; text: string } {
  writeFileSync(join(root, '.env'), dotenv)
  const env = { PATH: process.env.PATH ?? '', HOME: process.env.HOME ?? '' }
  const run = spawnSync(process.execPath, [bin, 'doctor'], { cwd: root, encoding: 'utf8', env })
  return { status: run.status, text: run.stdout + run.stderr }
}

/** One call of each Zendesk tool of the built shop, as Play answers it with no key. */
const playCalls: readonly (readonly [string, object])[] = [
  ['get-ticket', { ticket_id: 1 }],
  ['list-ticket-comments', { ticket_id: 1 }],
  ['search-tickets', { status: 'open' }],
  ['add-comment', { ticket_id: 1, ticket: { comment: { body: 'An example note.' } } }],
  ['update-status', { ticket_id: 3, ticket: { status: 'solved' } }],
]

/** The source and output of each Zendesk tool of the built shop, answered on fakes. */
export async function playAnswers(
  root: string,
): Promise<{ tool: string; source: string; output: unknown }[]> {
  setToolTable(compiledTools(root))
  useAnswers(root)
  try {
    const answers = []
    for (const [tool, input] of playCalls) {
      const answer = await connectorAnswer(`zendesk-tickets/${tool}`, input)
      answers.push({ tool, source: answer.source, output: answer.output })
    }
    return answers
  } finally {
    setToolTable(undefined)
  }
}
