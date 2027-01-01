import type { Io } from '../io.js'
import { grantOf, makeStoreCommand, storeScaffoldOf, type StoreScaffold } from './class-files.js'
import { filled, type Stub } from './project/stubs.js'

const camel = (kind: string): string =>
  kind.replace(/-([a-z0-9])/gu, (_, letter: string) => letter.toUpperCase())

/** The class baori make:memory writes: a subject, a purpose, keepDays and a shape with a max length. */
export const memoryStub: Stub = {
  name: 'memory.ts',
  text: `import { z } from 'zod'
import { Memory } from 'baori'

export class {{name}} extends Memory {
  override readonly subject = '{{subject}}'
  override readonly purpose = 'Keeps what the agent learns about each {{spoken}} between runs.'
  override readonly keepDays = 365
  override readonly shape = z.object({
    lastTopic: z.string().max(200).optional(),
    contacts: z.number().default(0),
  })
}
`,
}

/** The flow lines to add: recall before the reply, remember after it with .orContinue(), and the grant. */
function memoryFlowLines(scaffold: StoreScaffold): string[] {
  const { name, subject } = scaffold
  const grant = grantOf(scaffold)
  return [
    'Recall before the reply and remember after it, so a failed note never fails the reply:',
    `  .recall(${name}).about((c) => c.input.${camel(subject)}Id)`,
    '  ...the steps that reply...',
    `  .remember(${name}).with(() => ({ lastTopic: 'refund' })).increment('contacts').orContinue()`,
    `The ${camel(subject)}Id must be a trusted field of the input. Grant both in agent.yaml:`,
    `  memory: [${grant}:read, ${grant}:write]`,
  ]
}

/** baori make:memory: writes a memory class into the folder of its layer and prints the flow lines. */
export function makeMemoryCommand(args: readonly string[], io: Io): number {
  const scaffold = storeScaffoldOf('memory', args)
  const { name, subject } = scaffold
  const words = { name, subject, spoken: subject.replaceAll('-', ' ') }
  const text = filled(io.cwd, memoryStub, words)
  return makeStoreCommand({ scaffold, text, next: memoryFlowLines(scaffold) }, io)
}
