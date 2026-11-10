import type { CatalogCode } from '../src/index.js'
import { runConfig } from '../src/compile/config/run-config.js'
import { toolNameOf, toolNames } from '../src/connectors/tool-name.js'
import { connectionsFile, within } from './config-support.js'

type Case = readonly [CatalogCode, string, () => Promise<unknown>]

const one = (body: string) => () =>
  within({ 'config/connections.ts': connectionsFile(body) }, (root) => runConfig(root))

const later = (run: () => unknown) => () => Promise.resolve().then(run)

export const connectorCases: readonly Case[] = [
  [
    'connector-bad-tool-name',
    'a tool name from a server with a slash in it',
    later(() => toolNameOf('tracker', '../keys')),
  ],
  [
    'connector-tool-name-clash',
    'two tool names of one server that become the same',
    later(() => toolNames('tracker', ['create_issue', 'createIssue'])),
  ],
  ['connection-bad-address', 'an mcp connection with no address', one(`{ t: { driver: 'mcp' } }`)],
  [
    'connection-insecure-address',
    'an mcp connection whose address is http',
    one(`{ t: { driver: 'mcp', url: 'http://mcp.tracker.example/mcp' } }`),
  ],
]
