import type { CatalogCode } from '../../src/index.js'
import { listTools } from '../../src/connectors/mcp/guard-mcp.js'
import { failing, fakeMcp, listed, search, trackerProject } from './support.js'
import { mcpConnection } from '../../src/connectors/mcp/accept.js'
import { mcpTools } from '../../src/connectors/compile-tools.js'
import { connectorTool } from '../../src/connectors/tool-table.js'
import { buildProject } from '../../src/cli/build/build-project.js'

type Case = readonly [CatalogCode, string, () => Promise<unknown>]

const answered = (answer: object | undefined) => async (): Promise<unknown> => {
  const fake = fakeMcp(answer === undefined ? {} : { 'list tracker': answer })
  try {
    return await listTools(fake.guard(), 'tracker')
  } finally {
    fake.drop()
  }
}

const kind = (code: CatalogCode, name: string, what: string): Case => [
  code,
  what,
  answered(failing(name)),
]

const building = (changed: boolean) => async (): Promise<unknown> => {
  const project = trackerProject()
  const seams = { buildGuard: () => Promise.resolve(project.fake.binary) }
  try {
    if (!changed) project.key('')
    project.fake.answers({ 'list tracker': listed() })
    await buildProject(project.root, undefined, seams)
    project.fake.answers({ 'list tracker': listed(search) })
    return await buildProject(project.root, undefined, seams)
  } finally {
    project.drop()
  }
}

export const mcpCases: readonly Case[] = [
  kind('connector-unreachable', 'unreachable', 'an MCP server that cannot be reached'),
  kind('connector-answer-malformed', 'malformed', 'an MCP server whose tool list is not MCP'),
  kind('connector-drifted', 'drift', 'an MCP server that no longer takes a pinned call'),
  kind('connector-key-refused', 'refused', 'an MCP server that refuses the token'),
  kind('connector-protocol-version', 'version', 'an MCP server that speaks another version'),
  kind('connector-timeout', 'timeout', 'an MCP server that gives no answer in time'),
  kind('connector-redirect', 'redirect', 'an MCP server that answers with a redirect'),
  ['connector-no-key', 'an mcp connection with no pin and no key', building(false)],
  ['connector-pin-changed', 'an MCP server whose list differs from the pin', building(true)],
  kind('connector-key-unset', 'no-key', 'an MCP server asked for with its key not set'),
  [
    'connector-not-mcp',
    'accepting a connection that is not an mcp connection',
    (): Promise<unknown> =>
      Promise.resolve().then(() =>
        mcpConnection({ connections: { format: 1, connections: {} } }, 'ghost'),
      ),
  ],
  [
    'connector-read-unknown',
    'a read mark for a tool the pin does not hold',
    (): Promise<unknown> =>
      Promise.resolve().then(() =>
        mcpTools(
          { format: 1, connections: { t: { driver: 'mcp', settings: { read: ['x'] }, env: [] } } },
          [{ format: 1, connection: 't', protocol: '2025-06-18', tools: [] }],
        ),
      ),
  ],
  [
    'connector-tool-unknown',
    'a flow that names a connector tool the build does not know',
    (): Promise<unknown> => Promise.resolve().then(() => connectorTool('tracker/ghost')),
  ],
  ['connector-guard-failed', 'a guard that prints no answer', answered(undefined)],
]
