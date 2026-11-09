import type { CatalogCode } from '../src/index.js'
import { resolveConnection } from '../src/connections/resolve.js'
import { loadProject } from '../src/project/load-project.js'
import { within } from './config-support.js'
import { compileDesk } from './grant-support.js'

type Case = readonly [CatalogCode, string, () => Promise<unknown>]

const unreachable = async (): Promise<void> => {
  await Promise.resolve()
  resolveConnection('shop')
}

const leftover = (): Promise<unknown> =>
  within(
    {
      'app/.keep': '',
      'baori.config.ts': `export const config = { connections: { shop: { tools: [], hosts: [] } } }\n`,
    },
    (root) => loadProject(root),
  )

export const grantCases: readonly Case[] = [
  [
    'connection-not-granted',
    'a tool on a connection the agent does not grant',
    (): Promise<unknown> =>
      compileDesk({ tools: [{ name: 'LookupOrder', connection: 'shop' }], grants: [] }),
  ],
  [
    'connection-undeclared',
    'a tool on a connection config/ does not declare',
    (): Promise<unknown> => compileDesk({ tools: [{ name: 'LookupOrder', connection: 'ghost' }] }),
  ],
  [
    'connection-call',
    'a this.connection() call with no declaration',
    (): Promise<unknown> =>
      compileDesk({ tools: [{ name: 'LookupOrder', body: "return this.connection('shop')" }] }),
  ],
  ['connection-unreachable', 'this.connection() outside a running tool', unreachable],
  ['connections-in-config', 'a connections block left in baori.config.ts (AC-17)', leftover],
]
