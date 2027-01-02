import { pinnedFormat, recordedFormat } from '@baori/contract'

import { badFlag } from '../../errors/cli.js'
import { connectorFiles, type Scaffold } from './connector-files.js'

const DROPPED = new Set(['description', 'fake', 'version', 'encoding'])
const json = (value: unknown): string => `${JSON.stringify(value, null, 2)}\n`
const ADDRESS = /^(https:\/\/[^/?#@]+|http:\/\/(127\.0\.0\.1|localhost)(:[0-9]+)?)(\/[^?#]*)?$/u

/** The usage of baori make:connector for an MCP server, for its refusal and its help. */
export const mcpUsage = 'baori make:connector <name> --mcp <https address>'

/**
 * The files of a package backed by a vendor MCP server: its mcp block naming the server, whose
 * host is its one host, an empty pin and empty recorded answers, filled by pinning the server's
 * tools and recording answers into the package, and no API description or fake of its own.
 */
export function connectorFilesMcp(scaffold: Scaffold, url: string): Record<string, string> {
  if (!ADDRESS.test(url)) {
    throw badFlag(
      `baori make:connector --mcp takes the https address of the server, not ${url}`,
      mcpUsage,
    )
  }
  const files = connectorFiles(scaffold)
  const manifest = JSON.parse(files['package.json'] ?? '{}') as {
    files: string[]
    baori: Record<string, unknown>
  }
  const rest = Object.fromEntries(
    Object.entries(manifest.baori).filter(([key]) => !DROPPED.has(key)),
  )
  manifest.files = ['index.js', 'index.d.ts', 'pinned.json', 'answers.json', 'README.md']
  manifest.baori = {
    ...rest,
    hosts: [new URL(url).hostname],
    scopes: [],
    mcp: { url, pinned: 'pinned.json', answers: 'answers.json', read: [], tools: {} },
    tools: {},
  }
  const kept = Object.entries(files).filter(
    ([file]) => file !== 'openapi.json' && file !== 'fake.js',
  )
  return {
    ...Object.fromEntries(kept),
    'package.json': json(manifest),
    'pinned.json': json({
      format: pinnedFormat,
      connection: scaffold.driver,
      protocol: '2025-06-18',
      tools: [],
    }),
    'answers.json': json({ format: recordedFormat, connection: scaffold.driver, calls: [] }),
  }
}
