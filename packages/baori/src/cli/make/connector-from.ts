import type { PackageTool } from '@baori/contract'

import { fieldsOf } from '../../connector/mcp-fields.js'
import { exampleOf } from '../../connectors/openapi/example.js'
import { operationsOf, toolOf, type Operation } from '../../connectors/openapi/operations.js'
import { readSpec, type ApiSpec } from '../../connectors/openapi/read-spec.js'
import { serverHosts } from '../../connectors/openapi/servers.js'
import { fromNoOperation } from '../../errors/connectors/packages.js'
import { connectorFiles, type Scaffold } from './connector-files.js'

/** Where a package made from an API description comes from: the file, and the operations chosen. */
export interface FromDescription {
  readonly cwd: string
  readonly file: string
  readonly only?: readonly string[]
}

const READS = new Set(['GET', 'HEAD'])
const json = (value: unknown): string => `${JSON.stringify(value, null, 2)}\n`

interface Made {
  readonly operation: Operation
  readonly declared: PackageTool
  readonly answer: unknown
}

function made(driver: string, operation: Operation): Made {
  const tool = toolOf(driver, operation.name, operation)
  const read = READS.has(operation.method)
  const fields = Object.fromEntries(
    fieldsOf(tool.input, tool.output).map((field) => [field, 'personal']),
  )
  const declared: PackageTool = {
    operation: operation.shown,
    access: read ? 'read' : 'write',
    ...(!read && { idempotency: { accepted: false } }),
    fields,
  } as PackageTool
  return { operation, declared, answer: exampleOf(tool.output) }
}

function chosen(spec: ApiSpec, only: readonly string[] | undefined): Operation[] {
  const all = operationsOf(spec)
  const picked = only === undefined ? all : all.filter(({ shown }) => only.includes(shown))
  if (picked.length === 0)
    throw fromNoOperation(
      spec.file,
      all.map(({ shown }) => shown),
    )
  return picked
}

function fakeText(tools: readonly Made[]): string {
  const lines = tools.map(
    ({ operation, answer }) => `  '${operation.name}': () => (${JSON.stringify(answer)}),`,
  )
  return `export default {\n${lines.join('\n')}\n}\n`
}

function readmeText(scaffold: Scaffold, tools: readonly Made[]): string {
  const rows = tools.map(
    ({ operation, declared }) =>
      `| \`${operation.name}\` | ${declared.access} | ${operation.shown} |`,
  )
  return (
    `# ${scaffold.name}\n\n` +
    `The ${scaffold.driver} connector for Baori, written by baori make:connector --from its API ` +
    'description. Every field starts as personal; a person lowers each class they have checked.\n\n' +
    '## Tools\n\n| Tool | Access | Operation |\n| --- | --- | --- |\n' +
    `${rows.join('\n')}\n\n## Check it\n\nRun \`npm test\`. It runs the Baori connector suite on this folder.\n`
  )
}

/** What is left for a person once code has written the package: the mappings and the prose. */
export function leftForAPerson(scaffold: Scaffold): string[] {
  return [
    `Left for a person in connector-${scaffold.driver}/: the scopes each tool needs, the data class of`,
    'each field (all start as personal), the README prose, and the fake answers past the examples.',
  ]
}

/**
 * The files of a connector package made by code from an API description: one tool per chosen
 * operation, read for GET and HEAD and write otherwise, each write stating it takes no idempotency
 * key, the hosts of its servers, every field classed personal and a fake from the examples.
 */
export function connectorFilesFrom(
  scaffold: Scaffold,
  from: FromDescription,
): Record<string, string> {
  const spec = readSpec(from.cwd, scaffold.driver, from.file)
  const tools = chosen(spec, from.only).map((operation) => made(scaffold.driver, operation))
  const files = connectorFiles(scaffold)
  const manifest = JSON.parse(files['package.json'] ?? '{}') as { baori: Record<string, unknown> }
  const info = spec.document.info as { version?: unknown } | undefined
  manifest.baori = {
    ...manifest.baori,
    hosts: serverHosts(spec).hosts,
    scopes: [],
    version: typeof info?.version === 'string' ? info.version : '1',
    tools: Object.fromEntries(tools.map(({ operation, declared }) => [operation.name, declared])),
  }
  return {
    ...files,
    'package.json': json(manifest),
    'openapi.json': json(spec.whole(spec.document)),
    'fake.js': fakeText(tools),
    'README.md': readmeText(scaffold, tools),
  }
}
