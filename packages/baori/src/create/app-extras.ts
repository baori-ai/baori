import type { DraftDescription } from '@baori/contract'

import { pascalCase } from '../names.js'

/** A string as a quoted source literal. */
export const quoted = (text: string): string => JSON.stringify(text)

const driverOf = (pkg: string): string => pkg.replace(/^@baori\/connector-/u, '')

/** The config/connections.ts file, one entry per connection of the draft. */
export function connectionsFile(draft: DraftDescription): string {
  const entries = draft.connections.map(
    (connection) =>
      `  ${quoted(connection.name)}: { driver: ${quoted(driverOf(connection.driver))} },`,
  )
  const body = entries.length === 0 ? '{}' : `{\n${entries.join('\n')}\n}`
  return `import { defineConnections } from 'baori'\n\nexport const connections = defineConnections(${body})\n`
}

/** The one keyed http route of the drafted agent, so baori dev can start it on fakes (B-01-H step 9). */
export function entriesFile(draft: DraftDescription): string {
  const name = pascalCase(draft.name)
  return [
    "import { entry } from 'baori'",
    '',
    `import ${name} from '../app/${draft.name}/agents/${draft.name}/${name}.js'`,
    '',
    `entry(['http'], ${name})`,
    '',
  ].join('\n')
}

/** The AGENTS.md guide of the created app. */
export const agentsGuide = (draft: DraftDescription): string =>
  [
    `# ${draft.name}`,
    '',
    draft.job,
    '',
    'This is a Baori app. Each step under app/ starts as a draft. Build a step and its test, and the draft view draws it solid.',
    '',
    '- `npx baori dev` opens the draft view and plays the agent on fakes.',
    '- `npx baori build` compiles the plan; `npx baori test` runs the case tests.',
    '- Keys never go in code: connections read them in config/connections.ts.',
    '',
  ].join('\n')
