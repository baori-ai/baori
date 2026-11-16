import type { Approvers, Connections, Person } from '@baori/contract'

import { approversFormat } from '@baori/contract'

import type { ConnectorPackage } from '../connectors/package/registry.js'
import { badApprover } from '../errors/config/approvers.js'
import type { ApproverSpec, ApproverSpecs } from './define-approvers.js'

/**
 * The user id shape of each channel driver: a Slack user id is U or W then capitals and digits, and
 * a Teams id is the person's Microsoft directory object id, a lowercase GUID.
 */
const idShapes: Readonly<Record<string, RegExp>> = {
  slack: /^[UW][A-Z0-9]+$/u,
  teams: /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/u,
}

/** Where a person's id is copied from, in each channel. */
const idSources: Readonly<Record<string, string>> = {
  teams: "Copy the person's object id from Microsoft Entra, in lowercase",
}

const NAME = /^[a-z][a-z0-9-]*$/u

/** What approvers are checked against: the compiled connections and the connector packages. */
export interface ApproverSources {
  readonly connections: Connections
  readonly packages: readonly ConnectorPackage[]
}

function channelOf(sources: ApproverSources, identity: string, connection: string): string {
  const declared = sources.connections.connections[connection]
  if (declared === undefined) {
    throw badApprover(
      identity,
      `names the channel ${connection}, which config/connections.ts does not declare`,
    )
  }
  const pack = sources.packages.find(({ block }) => block.driver === declared.driver)
  const channel = pack?.block.approvals?.channel
  if (channel === undefined) {
    throw badApprover(
      identity,
      `names the channel ${connection}, whose driver ${declared.driver} declares no approval channel`,
    )
  }
  return channel
}

interface Given {
  readonly identity: string
  readonly connection: string
  readonly id: unknown
}

function checkId({ identity, connection, id }: Given, channel: string): string {
  const shape = idShapes[channel] ?? NAME
  if (typeof id === 'string' && shape.test(id)) return id
  throw badApprover(
    identity,
    `gives ${connection} the value ${JSON.stringify(id)}, which is not a ${channel} user id. ` +
      `${idSources[channel] ?? "Copy the member id from the person's profile"}, never a display name or an email`,
  )
}

function personOf(sources: ApproverSources, identity: string, spec: ApproverSpec): Person {
  if (!NAME.test(identity)) {
    throw badApprover(identity, 'is not an identity name. Name it in kebab-case, like support-lead')
  }
  const { roles = [], ...named } = spec
  const channels = Object.entries(named)
    .sort(([a], [b]) => (a < b ? -1 : Number(a > b)))
    .map(([connection, id]) => [
      connection,
      checkId({ identity, connection, id }, channelOf(sources, identity, connection)),
    ])
  return { roles: [...roles], channels: Object.fromEntries(channels) as Record<string, string> }
}

function checkUnique(people: readonly [string, Person][]): void {
  const seen = new Map<string, string>()
  for (const [identity, person] of people) {
    for (const [connection, id] of Object.entries(person.channels)) {
      const first = seen.get(`${connection}:${id}`)
      if (first !== undefined) {
        throw badApprover(identity, `gives ${connection} the user id ${id}, which ${first} has too`)
      }
      seen.set(`${connection}:${id}`, identity)
    }
  }
}

/** Compiles config/approvers.ts to .baori/approvers.json, refusing an entry with a sentence that names it. */
export function compileApprovers(specs: ApproverSpecs, sources: ApproverSources): Approvers {
  const people = Object.entries(specs)
    .sort(([a], [b]) => (a < b ? -1 : Number(a > b)))
    .map(([identity, spec]): [string, Person] => [identity, personOf(sources, identity, spec)])
  checkUnique(people)
  return { format: approversFormat, people: Object.fromEntries(people) }
}
