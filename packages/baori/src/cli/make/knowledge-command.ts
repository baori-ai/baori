import type { Io } from '../io.js'
import { grantOf, makeStoreCommand, storeScaffoldOf, type StoreScaffold } from './class-files.js'
import { filled, type Stub } from './project/stubs.js'

/** The class baori make:knowledge writes: a purpose and a folder to read from. */
export const knowledgeStub: Stub = {
  name: 'knowledge.ts',
  text: `import { Knowledge } from 'baori'

export class {{name}} extends Knowledge {
  override readonly purpose = 'Answers from what the business wrote down.'
  override readonly from = 'knowledge/{{grant}}'
}
`,
}

/** The flow line to add and the grant, with where the documents go. */
function knowledgeFlowLines(scaffold: StoreScaffold): string[] {
  const grant = grantOf(scaffold)
  return [
    `Put the documents in knowledge/${grant}/ as Markdown with headings, then search before the reply:`,
    `  .search(${scaffold.name}).for((c) => c.input.question)`,
    'What a search returns is untrusted. Grant it in agent.yaml:',
    `  knowledge: [${grant}:read]`,
  ]
}

/** baori make:knowledge: writes a knowledge class into the folder of its layer and prints the flow line. */
export function makeKnowledgeCommand(args: readonly string[], io: Io): number {
  const scaffold = storeScaffoldOf('knowledge', args)
  const words = { name: scaffold.name, grant: grantOf(scaffold) }
  const text = filled(io.cwd, knowledgeStub, words)
  return makeStoreCommand({ scaffold, text, next: knowledgeFlowLines(scaffold) }, io)
}
