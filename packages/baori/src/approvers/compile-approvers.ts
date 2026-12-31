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

/** One plain address: no display name and no list. */
const ADDRESS = /^[^\s@<>",;]+@[^\s@<>",;]+$/u

const NAME = /^[a-z][a-z0-9-]*$/u

/** What approvers are checked against: the compiled connections and the connector packages. */
export interface ApproverSources {
  readonly connections: Connections
  readonly packages: readonly ConnectorPackage[]
}

/** The channel of a mail connection, whose people are reached at an address. */
const EMAIL = 'email'

function channelOf(sources: ApproverSources, identity: string, connection: string): string {
  const declared = sources.connections.connections[connection]
  if (declared === undefined) {
    throw badApprover(
      identity,
      `names the channel ${connection}, which config/connections.ts does not declare`,
    )
  }
  const pack = sources.packages.find(({ block }) => block.driver === declared.driver)
  const channel = pack?.block.transport === 'mail' ? EMAIL : pack?.block.approvals?.channel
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

function checkAddress({ identity, connection, id }: Given): string {
  if (typeof id === 'string' && id.length <= 254 && ADDRESS.test(id)) return id
  throw badApprover(
    identity,
    `gives ${connection} the value ${JSON.stringify(id)}, which is not one plain email address. ` +
      'Write the address alone, like sara@shop.example',
  )
}

/** A subject at an issuer: the issuer's own id for the person, never an email. */
function usersOf(identity: string, users: unknown): Record<string, string> {
  const given = Object.entries((users ?? {}) as Record<string, unknown>)
  for (const [issuer, subject] of given) {
    const fits = typeof subject === 'string' && subject !== '' && subject.length <= 255
    if (!NAME.test(issuer) || !fits || subject.includes('@')) {
      throw badApprover(
        identity,
        `gives the issuer ${issuer} the subject ${JSON.stringify(subject)}, which is not a subject. ` +
          "Copy the person's sub from the issuer, never an email",
      )
    }
  }
  return Object.fromEntries(given.sort(([a], [b]) => (a < b ? -1 : 1))) as Record<string, string>
}

/** The marks a person carries: each is kept only when it is true. */
function marksOf(identity: string, given: Record<string, unknown>): Record<string, true> {
  const marks = Object.entries(given).filter(([, value]) => value !== undefined)
  for (const [mark, value] of marks) {
    if (typeof value === 'boolean') continue
    throw badApprover(
      identity,
      `gives ${mark} a value that is not true or false. Write ${mark}: true`,
    )
  }
  return Object.fromEntries(
    marks.filter(([, value]) => value === true).map(([mark]) => [mark, true]),
  )
}

/** Where a person is reached: their user id in each channel, and their address in each mail connection. */
function reachedAt(
  sources: ApproverSources,
  identity: string,
  named: Record<string, unknown>,
): { channels: Record<string, string>; emails: Record<string, string> } {
  const channels: Record<string, string> = {}
  const emails: Record<string, string> = {}
  for (const [connection, id] of Object.entries(named).sort(([a], [b]) =>
    a < b ? -1 : Number(a > b),
  )) {
    const channel = channelOf(sources, identity, connection)
    const given = { identity, connection, id }
    if (channel === EMAIL) emails[connection] = checkAddress(given)
    else channels[connection] = checkId(given, channel)
  }
  return { channels, emails }
}

function personOf(sources: ApproverSources, identity: string, spec: ApproverSpec): Person {
  if (!NAME.test(identity)) {
    throw badApprover(identity, 'is not an identity name. Name it in kebab-case, like support-lead')
  }
  const { roles = [], users, operator, personalData, ...named } = spec
  const people = usersOf(identity, users)
  const marked = marksOf(identity, { operator, personalData })
  const { channels, emails } = reachedAt(sources, identity, named)
  return {
    roles: [...roles],
    channels,
    ...(Object.keys(emails).length > 0 && { emails }),
    ...(Object.keys(people).length > 0 && { users: people }),
    ...marked,
  }
}

function checkUnique(people: readonly [string, Person][]): void {
  const seen = new Map<string, string>()
  for (const [identity, person] of people) {
    for (const [connection, id] of Object.entries({
      ...person.channels,
      ...person.emails,
    })) {
      const key = `${connection}:${id.toLowerCase()}`
      const first = seen.get(key)
      if (first !== undefined) {
        const what = connection in person.channels ? 'user id' : 'address'
        throw badApprover(identity, `gives ${connection} the ${what} ${id}, which ${first} has too`)
      }
      seen.set(key, identity)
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
