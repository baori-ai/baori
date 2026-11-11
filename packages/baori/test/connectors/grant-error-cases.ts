import type { CatalogCode } from '../../src/index.js'
import { buildProject } from '../../src/cli/build/build-project.js'
import { create, listed, search, trackerProject } from './support.js'
import { createStep, searchStep, writeTicket, type Ticket } from './ticket.js'

type Case = readonly [CatalogCode, string, () => Promise<unknown>]

const building = (ticket: Ticket) => async (): Promise<unknown> => {
  const project = trackerProject()
  try {
    project.fake.answers({ 'list tracker': listed(search, create) })
    writeTicket(project.root, ticket)
    const buildGuard = (): Promise<string> => Promise.resolve(project.fake.binary)
    return await buildProject(project.root, undefined, { buildGuard })
  } finally {
    project.drop()
  }
}

export const connectorGrantCases: readonly Case[] = [
  [
    'connector-not-granted',
    'an agent that calls a connector tool with no grant line',
    building({ tools: [], connections: ['tracker:write'], steps: searchStep }),
  ],
  [
    'connector-grant-access',
    'a connector tool granted read that is a write',
    building({
      tools: ['tracker/create-issue: read'],
      connections: ['tracker:write'],
      steps: createStep,
    }),
  ],
  [
    'connector-grant-unknown',
    'a grant line that names a tool the connection does not have',
    building({ tools: ['tracker/ghost: read'], connections: [], steps: '' }),
  ],
]
