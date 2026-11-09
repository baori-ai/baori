import type { AgentManifest } from '@baori/contract'

import { connectionHosts, manifestWidens, type Declared } from '../../errors/declarations.js'
import { serviceMismatch } from '../../errors/narrowing.js'
import { toolConnection } from '../../connections/tool-connection.js'
import type { Project } from '../../project/load-project.js'
import type { Tool } from '../../steps/Tool.js'
import type { Fields } from '../scope.js'

/** A tool entry of agent.yaml, in its object form. */
export interface ToolDeclaration {
  readonly access: 'read' | 'write'
  readonly hosts?: string[]
  readonly secrets?: string[]
  readonly risk?: 'low' | 'medium' | 'high'
  readonly approval?: string
  readonly unique?: string[]
  readonly idempotency?: Fields
  readonly reconcile?: boolean
}

/** The tool, its name and what agent.yaml declares for it. */
export interface Transported {
  readonly tool: Tool
  readonly name: string
  readonly declaration: ToolDeclaration
  readonly who: Declared
}

const same = (a: readonly string[], b: readonly string[]): boolean =>
  a.length === b.length && a.every((host) => b.includes(host))

function secretHosts(manifest: AgentManifest, secret: string): readonly string[] | undefined {
  const secrets = manifest.secrets
  if (secrets === undefined || Array.isArray(secrets)) return undefined
  return secrets[secret]?.hosts
}

function checkSecrets(
  manifest: AgentManifest,
  used: Transported,
  connection: [string, readonly string[]],
): void {
  for (const secret of used.declaration.secrets ?? used.tool.secrets) {
    const hosts = secretHosts(manifest, secret)
    if (hosts === undefined || same(hosts, connection[1])) continue
    const clash = { connection: connection[0], hosts: connection[1], secret, secretHosts: hosts }
    throw connectionHosts(used.who, clash)
  }
}

function hostsOf(
  used: Transported,
  connection: [string, readonly string[]] | undefined,
): readonly string[] | undefined {
  const allowed = connection?.[1] ?? []
  const asked = used.declaration.hosts
  const outside = asked?.find((host) => !allowed.includes(host))
  if (outside !== undefined) {
    throw manifestWidens(used.who, { host: outside, connection: connection?.[0] ?? used.name })
  }
  return asked ?? connection?.[1]
}

function serviceOf(used: Transported, connection: string | undefined): string | undefined {
  const named = used.tool.service
  if (named === undefined || connection === undefined || named === connection) {
    return named ?? connection
  }
  throw serviceMismatch(used.who, { service: named, connection })
}

const ranks = { low: 0, medium: 1, high: 2 } as const
type Risk = keyof typeof ranks

/** Of two risk levels, the higher one: the narrower handling wins. */
export function narrowerRisk(first: Risk | undefined, second: Risk | undefined): Risk | undefined {
  if (first === undefined || second === undefined) return first ?? second
  return ranks[first] >= ranks[second] ? first : second
}

/** The connection, service, hosts and secrets of a tool: from its connection, narrowed by agent.yaml. */
export function transportOf(project: Project, manifest: AgentManifest, used: Transported): Fields {
  const found = toolConnection(project, manifest, used)
  const hosts = found?.[1].hosts
  const connection: [string, readonly string[]] | undefined =
    found === undefined ? undefined : [found[0], hosts ?? []]
  if (connection !== undefined && hosts !== undefined) checkSecrets(manifest, used, connection)
  const secrets = used.declaration.secrets ?? used.tool.secrets
  return {
    service: serviceOf(used, connection?.[0]),
    connection: connection?.[0],
    hosts: hostsOf(used, connection),
    secrets,
  }
}
