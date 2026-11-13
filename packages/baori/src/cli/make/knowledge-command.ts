import type { Io } from '../io.js'
import { grantOf, makeStoreCommand, storeScaffoldOf, type StoreScaffold } from './class-files.js'

/** The class baori make:knowledge writes: a purpose and a folder to read from. */
export function knowledgeClassText(scaffold: StoreScaffold): string {
  return [
    `import { Knowledge } from 'baori'`,
    '',
    `export class ${scaffold.name} extends Knowledge {`,
    `  override readonly purpose = 'Answers from what the business wrote down.'`,
    `  override readonly from = 'knowledge/${grantOf(scaffold)}'`,
    '}',
    '',
  ].join('\n')
}

/** The flow line to add and the grant, with where the documents go. */
export function knowledgeFlowLines(scaffold: StoreScaffold): string[] {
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
  return makeStoreCommand(
    { scaffold, text: knowledgeClassText(scaffold), next: knowledgeFlowLines(scaffold) },
    io,
  )
}
