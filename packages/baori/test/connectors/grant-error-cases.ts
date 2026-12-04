import type { AgentManifest } from '@baori/contract'

import type { CatalogCode } from '../../src/index.js'
import { buildProject } from '../../src/cli/build/build-project.js'
import { checkConnectorGrants } from '../../src/connectors/grants.js'
import { create, listed, search, trackerProject } from './support.js'
import { createStep, searchStep, writeTicket, type Ticket } from './ticket.js'

type Case = readonly [CatalogCode, string, () => Promise<unknown>]

/** An agent granted notion/read-blocks, a tool the notion connection's source block names. */
export const grantingSourceTool =
  (tool = 'notion/read-blocks') =>
  async (): Promise<unknown> => {
    const source = {
      changes: {
        tool: 'query-database',
        marker: 'm',
        next: 'n',
        items: 'i',
        id: 'id',
        deleted: 'd',
      },
      read: { tool: 'read-blocks', id: 'block_id' },
      search: { tool: 'search-pages', query: 'q', items: 'i', id: 'id' },
    }
    const connections = { connections: { notion: { driver: 'notion', source } } }
    const tools = { tools: { [tool]: {} } }
    await Promise.resolve()
    const manifest = { tools: { [tool]: 'read' } } as unknown as AgentManifest
    checkConnectorGrants(
      { agent: 'helper', file: 'app/helper/agent.yaml', manifest },
      connections as unknown as Parameters<typeof checkConnectorGrants>[1],
      tools as unknown as Parameters<typeof checkConnectorGrants>[2],
    )
    return undefined
  }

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
  [
    'connector-grant-source-only',
    "a grant line that names a tool only a knowledge set's source sync calls",
    grantingSourceTool(),
  ],
]
