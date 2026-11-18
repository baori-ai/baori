import { existsSync } from 'node:fs'
import { join } from 'node:path'

import { checkConnector, explain, type ConnectorMetadata } from '@baori/contract'

import { approvalFindings } from './checks-approvals.js'
import { sourceFindings } from './checks-source.js'
import { serverHosts } from '../connectors/openapi/servers.js'
import { operationsOf, toolOf, type Operation } from '../connectors/openapi/operations.js'
import { readSpec, type ApiSpec } from '../connectors/openapi/read-spec.js'
import { manifestAt } from '../connectors/package/package-reader.js'
import { operationHosts } from '../connectors/package/package-server.js'
import { unknownRequired } from '../connectors/package/package-tools.js'
import { connectorDriverOf, sourceProblem } from '../connectors/package/registry.js'

/** The version of the suite: what a package records as `suite` in its baori block once it passes. */
export const suiteVersion = 4

/** The rules of the suite, each by the words a failed check names it with. */
export const rules = {
  shape: 'wrong shape',
  host: 'host not declared',
  write: 'write not marked',
  idempotency: 'write with no idempotency statement',
  fake: 'fake does not answer',
  secret: 'secret in output',
  signing: 'events with no signing method',
  events: 'event sample does not fit its shape',
  approvals: 'approval channel not usable',
  source: 'source does not answer',
  pin: 'pin does not match its hashes',
  recorded: 'tool with no recorded answer',
  read: 'read names a tool not pinned',
  classed: 'field with no data class',
  scopes: 'tool wider than its scopes',
  addresses: 'write that addresses people with no addressee declaration',
} as const

/** One rule of the suite. */
export type Rule = (typeof rules)[keyof typeof rules]

/** One failed check: the rule broken, the tool when one is at fault, and the sentence to read. */
export interface Finding {
  readonly rule: Rule
  readonly tool?: string
  readonly sentence: string
}

/** A connector package backed by a vendor MCP server, before its pin and answers are read. */
export interface McpPackage {
  readonly name: string
  readonly folder: string
  readonly block: ConnectorMetadata
  readonly mcp: NonNullable<ConnectorMetadata['mcp']>
}

/** A connector package as the suite reads it: its name, its folder, its block and its description. */
export interface Checked {
  readonly name: string
  readonly folder: string
  readonly block: ConnectorMetadata
  readonly spec: ApiSpec
  readonly operations: readonly Operation[]
}

const READS = new Set(['GET', 'HEAD'])

/** A finding in the one form every sentence of the suite has: who, which rule, and what to do. */
export function finding(rule: Rule, about: { name: string; tool?: string }, why: string): Finding {
  const who = about.tool === undefined ? about.name : `${about.name}, tool ${about.tool}`
  return {
    rule,
    ...(about.tool !== undefined && { tool: about.tool }),
    sentence: `${who}: ${rule}: ${why}`,
  }
}

function blockProblem(name: string, block: ConnectorMetadata, folder: string): string | undefined {
  if (connectorDriverOf(name) !== block.driver) {
    return (
      `the package name must be @baori/connector-${block.driver} or ` +
      `@<scope>/baori-connector-${block.driver}, since its driver is ${block.driver}.`
    )
  }
  if (block.suite > suiteVersion) {
    return `it records suite version ${String(block.suite)}, and this suite is version ${String(suiteVersion)}. Update baori.`
  }
  const files = block.mcp ? [block.mcp.pinned, block.mcp.answers] : [block.description, block.fake]
  const gone = files.find((file) => !existsSync(join(folder, file ?? '')))
  if (gone !== undefined)
    return `its baori block names the file ${gone}, which is not in the package.`
  const source = sourceProblem(block)
  return source === undefined ? undefined : `${source}. Name a read tool the package declares.`
}

/** Reads a package folder as data. A package the suite cannot read at all is one wrong shape finding. */
export function readPackage(folder: string): Checked | McpPackage | Finding {
  const manifest = manifestAt(join(folder, 'package.json')) as { name?: unknown; baori?: unknown }
  const name = typeof manifest.name === 'string' ? manifest.name : folder
  const wrong = (why: string): Finding => finding(rules.shape, { name }, why)
  if (manifest.baori === undefined || typeof manifest.name !== 'string') {
    return wrong('its package.json needs a name and a baori block.')
  }
  const checked = checkConnector(manifest.baori)
  if (!checked.ok) {
    return wrong(`its baori block is not what a connector declares: ${explain(checked.problems)}.`)
  }
  const block = checked.value
  const problem = blockProblem(name, block, folder)
  if (problem !== undefined) return wrong(problem)
  if (block.mcp !== undefined) return { name, folder, block, mcp: block.mcp }
  try {
    const spec = readSpec(folder, block.driver, block.description)
    return { name, folder, block, spec, operations: operationsOf(spec) }
  } catch (error) {
    return wrong(`its API description cannot be used. ${(error as Error).message}`)
  }
}

function hostFindings({ name, block, spec, operations }: Checked): Finding[] {
  if (block.transport === 'mail') return []
  return [...new Set([...serverHosts(spec).hosts, ...operationHosts(operations)])]
    .filter((host) => !block.hosts.includes(host))
    .map((host) =>
      finding(
        rules.host,
        { name },
        `its API description names the server host ${host}, which its hosts do not list. ` +
          `Add ${host} to hosts in the baori block, or remove that server.`,
      ),
    )
}

function toolFindings(pack: Checked, tool: string): Finding[] {
  const declared = pack.block.tools[tool]
  const operation = pack.operations.find(({ shown }) => shown === declared?.operation)
  const about = { name: pack.name, tool }
  if (declared === undefined || operation === undefined) {
    const why = `it names the operation ${String(declared?.operation)}, which the API description does not hold.`
    return [finding(rules.shape, about, why)]
  }
  const unknown = unknownRequired(
    toolOf(pack.block.driver, tool, operation).input,
    declared.required,
  )
  if (unknown !== undefined) {
    const why = `it requires the input field ${unknown}, which its operation does not take. Name a field of the operation's input.`
    return [finding(rules.shape, about, why)]
  }
  if (declared.access === 'read') {
    if (READS.has(operation.method)) return []
    if (declared.query === true && operation.method === 'POST') return []
    const why =
      `it is declared a read, but its operation is a ${operation.method}, and only GET and ` +
      'HEAD read, or a POST marked query: true that only queries. Set its access to write.'
    return [finding(rules.write, about, why)]
  }
  if (declared.idempotency !== undefined) return []
  const why =
    'it is a write that does not say whether the far side accepts an idempotency key. Add ' +
    'idempotency: { accepted: false }, or accepted: true with the header or the field.'
  return [finding(rules.idempotency, about, why)]
}

/**
 * The checks that read data only: hosts declared, every write marked, every write's idempotency
 * stated, an approval channel that can be answered, and a source whose tools take its fields.
 */
export function shapeFindings(pack: Checked): Finding[] {
  const tools = Object.keys(pack.block.tools).sort()
  return [
    ...hostFindings(pack),
    ...tools.flatMap((tool) => toolFindings(pack, tool)),
    ...approvalFindings(pack),
    ...sourceFindings(pack),
  ]
}
