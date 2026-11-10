import type { CatalogCode } from '../src/index.js'
import { runConfig } from '../src/compile/config/run-config.js'
import { connectionsFile, within } from './config-support.js'

type Case = readonly [CatalogCode, string, () => Promise<unknown>]

const one = (body: string) => () =>
  within({ 'config/connections.ts': connectionsFile(body) }, (root) => runConfig(root))

export const connectorCases: readonly Case[] = [
  ['connection-bad-address', 'an mcp connection with no address', one(`{ t: { driver: 'mcp' } }`)],
  [
    'connection-insecure-address',
    'an mcp connection whose address is http',
    one(`{ t: { driver: 'mcp', url: 'http://mcp.tracker.example/mcp' } }`),
  ],
]
