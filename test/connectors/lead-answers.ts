import { spawnSync } from 'node:child_process'

import { connectorAnswer, useAnswers } from '../../packages/baori/src/connectors/fakes/answer.js'
import { setToolTable } from '../../packages/baori/src/connectors/tool-table.js'
import { compiledTools } from '../../packages/baori/src/connectors/tools-file.js'
import { bin } from '../cli-harness.js'
import { leadsCopy } from './lead-follow-up.js'

/** Values planted in the environment of a build and a doctor run, which no output may name. */
export const plantedLeads = {
  HUBSPOT_CLIENT_ID: 'planted-hubspot-client-id-5d2e',
  HUBSPOT_CLIENT_SECRET: 'planted-hubspot-client-secret-8a4f',
  ANTHROPIC_API_KEY: 'planted-anthropic-key-3c7b',
  MAIL_USERNAME: 'planted-mail-username-6e1a',
  MAIL_PASSWORD: 'planted-mail-password-9b4c',
}

/** A copy of the lead example built with the planted values in its environment, and what it printed. */
export interface BuiltLeads {
  readonly root: string
  readonly printed: string
  readonly drop: () => void
}

export function builtLeads(): BuiltLeads {
  const copy = leadsCopy()
  const env = { ...process.env, ...plantedLeads }
  const run = spawnSync(process.execPath, [bin, 'build'], { cwd: copy.root, encoding: 'utf8', env })
  if (run.status !== 0) throw new Error(`the lead example build failed: ${run.stderr}`)
  return { ...copy, printed: run.stdout + run.stderr }
}

const search = (propertyName: string, operator: string, value: string): object => ({
  filterGroups: [{ filters: [{ propertyName, operator, value }] }],
})

/** One call of each HubSpot tool of the built example, as Play answers it with no key. */
const playCalls: readonly (readonly [string, object])[] = [
  ['get-contact', { contactId: '501' }],
  ['search-contacts', search('email', 'EQ', 'robin.example@example.com')],
  ['create-contact', { properties: { email: 'casey.example@example.com', firstname: 'Casey' } }],
  ['update-contact', { contactId: '502', properties: { company: 'Sample Studio North' } }],
  ['get-deal', { dealId: '801' }],
  ['search-deals', search('dealname', 'CONTAINS_TOKEN', 'ovens')],
  ['update-deal', { dealId: '802', properties: { dealstage: 'closedwon' } }],
  [
    'create-note',
    {
      properties: { hs_note_body: 'Sent the price list.', hs_timestamp: '2026-01-06T10:00:00Z' },
      associations: [{ to: { id: '501' } }],
    },
  ],
  ['search-notes', search('associations.contact', 'EQ', '501')],
]

/** The source and output of each HubSpot tool of the built example, answered on fakes. */
export async function leadAnswers(
  root: string,
): Promise<{ tool: string; source: string; output: unknown }[]> {
  setToolTable(compiledTools(root))
  useAnswers(root)
  try {
    const answers = []
    for (const [tool, input] of playCalls) {
      const answer = await connectorAnswer(`hubspot/${tool}`, input)
      answers.push({ tool, source: answer.source, output: answer.output })
    }
    return answers
  } finally {
    setToolTable(undefined)
  }
}
