import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

import type { Rig, StreamEvent } from '../worker-harness.js'

/** The support triage example the triage agent lives in. */
export const shop = join(
  dirname(fileURLToPath(import.meta.url)),
  '..',
  '..',
  'examples',
  'support-triage',
  'agents',
)

const plantedFolder = join(shop, 'tests', 'support', 'fixtures', 'planted')

/** The events of each run of the story, by its name in the story. */
export type Story = Record<string, readonly StreamEvent[] | undefined>

/** The keys a model connection would read, cleared so the story runs as a new shop runs it: with no key. */
const keyNames = ['ANTHROPIC_API_KEY', 'OPENAI_API_KEY', 'MISTRAL_API_KEY', 'BAORI_MEMORY_KEY']

export function withoutKeys(): void {
  for (const name of keyNames) Reflect.deleteProperty(process.env, name)
}

/** A ticket of the shoe shop, from one customer about one order. */
interface Ticket {
  readonly id: string
  readonly customerId: string
  readonly orderId: string
  readonly body: string
}

export const ticket = (asked: Ticket): Record<string, string> => ({ ...asked, subject: 'Question' })

/** The documents planted in the Drive source of Policies, read from the fixture folder. */
function plantedDocuments(): Record<string, string> {
  return Object.fromEntries(
    ['gift-cards.md', 'staff.md'].map((name) => [
      name,
      readFileSync(join(plantedFolder, name), 'utf8'),
    ]),
  )
}

interface FakeKnowledge {
  readonly Knowledge: { fake: (cls: unknown, documents: Record<string, string>) => void }
}

/** Gives the Drive source of Policies the planted documents, through the testing module the worker reads. */
export async function planted(): Promise<void> {
  const testing = (await import('../../packages/baori/dist/testing/index.js')) as FakeKnowledge
  const policies = '../../examples/support-triage/agents/app/support/knowledge/Policies.js'
  const { Policies } = (await import(policies)) as { Policies: unknown }
  testing.Knowledge.fake(Policies, plantedDocuments())
}

/** The value of the first custom event of a name in a run. */
export const customOf = (
  events: readonly StreamEvent[],
  name: string,
): Record<string, unknown> | undefined =>
  events.find((event) => event.type === 'CUSTOM' && event.name === name)?.value

/** The last finished event of a step in a run. */
export const stepOf = (
  events: readonly StreamEvent[],
  step: string,
): { status?: string; output?: unknown } | undefined =>
  [...events]
    .reverse()
    .find((event) => event.type === 'STEP_FINISHED' && event.stepName === step) as
    { status?: string; output?: unknown } | undefined

/** Shows or erases Sara, the returning customer, through the guard. */
export async function bySaraAgain(
  rig: Rig,
  action: 'show' | 'erase',
): Promise<Record<string, unknown>> {
  const { json } = await rig.guard.post(`/api/subjects/${action}`, { kind: 'customer', id: 'C-21' })
  return json as Record<string, unknown>
}
