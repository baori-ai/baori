import assert from 'node:assert/strict'

import { compileWithWarnings, type Compiled } from '../../src/compile/compile-agent.js'
import { BuildError, type CatalogCode } from '../../src/index.js'
import { connectionsFile, projectWith, within } from '../config-support.js'

/** The default CustomerNotes class file, under app/support/memory/. */
export const notesClass = [
  `import { z } from 'zod'`,
  `import { Memory } from 'BAORI'`,
  'export class CustomerNotes extends Memory {',
  `  override readonly key = 'notes'`,
  `  override readonly subject = 'customer'`,
  `  override readonly purpose = 'Knows a returning customer.'`,
  '  override readonly shape = z.object({',
  '    lastTopic: z.string().max(200).optional(),',
  '    contacts: z.number().default(0),',
  '    topics: z.array(z.string().max(40)).max(5).default([]),',
  '  })',
  '}',
  '',
].join('\n')

/** The default Policies class file, under app/support/knowledge/. */
export const policiesClass = [
  `import { Knowledge, folder, source } from 'BAORI'`,
  'export class Policies extends Knowledge {',
  `  override readonly purpose = 'Answers from what the shop wrote down.'`,
  '  override readonly from = [',
  `    'knowledge/policies',`,
  `    folder('knowledge/faq').dataClass('internal'),`,
  `    source('drive', 'Policies'),`,
  '  ]',
  '}',
  '',
].join('\n')

/** What a desk project holds: the flow body, the grants and any class files to replace. */
export interface MemoryDesk {
  readonly flow: string
  readonly memory?: readonly string[] | undefined
  readonly knowledge?: readonly string[] | undefined
  readonly input?: string
  readonly files?: Readonly<Record<string, string>>
}

function agentFile(desk: MemoryDesk): string {
  return [
    `import { z } from 'zod'`,
    `import { Agent, Tool, type AgentFlow } from 'BAORI'`,
    `import { CustomerNotes } from '../../memory/CustomerNotes.js'`,
    `import { Policies } from '../../knowledge/Policies.js'`,
    'export default class Desk extends Agent {',
    `  override readonly input = ${desk.input ?? 'z.object({ customerId: z.string().meta({ trusted: true }), question: z.string() })'}`,
    '  override readonly output = z.object({})',
    '  override flow(): AgentFlow {',
    `    return this${desk.flow}`,
    '  }',
    '}',
    'void CustomerNotes',
    'void Tool',
    'void Policies',
    '',
  ].join('\n')
}

const list = (name: string, grants: readonly string[] | undefined): string[] =>
  grants === undefined ? [] : [`${name}: [${grants.join(', ')}]`]

/** The files of a desk project in the support module with one memory and one knowledge set. */
export function memoryDeskFiles(desk: MemoryDesk): Record<string, string> {
  return {
    'app/support/agents/desk/agent.yaml': [
      'name: desk',
      'version: 1.0.0',
      'job: Answer the desk.',
      'risk: low',
      ...list('memory', desk.memory),
      ...list('knowledge', desk.knowledge),
      '',
    ].join('\n'),
    'app/support/agents/desk/Desk.ts': agentFile(desk),
    'app/support/memory/CustomerNotes.ts': notesClass,
    'app/support/knowledge/Policies.ts': policiesClass,
    'config/connections.ts': connectionsFile(`{ drive: { driver: 'fakes' } }`),
    ...desk.files,
  }
}

/** Compiles the desk agent and drops the project after. */
export const compileMemoryDesk = (desk: MemoryDesk): Promise<Compiled> =>
  within(memoryDeskFiles(desk), (root) => compileWithWarnings({ root, agent: 'desk' }))

/** A written desk project kept between compiles, for the committed shape record. */
export const memoryDeskProject = (desk: MemoryDesk): ReturnType<typeof projectWith> =>
  projectWith(memoryDeskFiles(desk))

/** The usual flow: recall about the customer, search for the question, remember after. */
export const usualFlow = [
  '.recall(CustomerNotes).about((c) => c.input.customerId)',
  '.search(Policies).for((c) => c.input.question)',
  `.remember(CustomerNotes).with(() => ({ lastTopic: 'refund' })).increment('contacts').orContinue()`,
].join('')

export const allGrants = {
  memory: ['customer-notes:read', 'customer-notes:write'],
  knowledge: ['policies:read'],
} as const

/** The message of the build error a run stops with, checked against its catalog code. */
export async function refusal(run: Promise<unknown>, code: CatalogCode): Promise<string> {
  try {
    await run
  } catch (error) {
    assert.ok(error instanceof BuildError, String(error))
    assert.equal(error.code, code, error.message)
    return error.message
  }
  return assert.fail(`the build did not refuse with ${code}`)
}
