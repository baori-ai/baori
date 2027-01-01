import type { Addresses, ConnectorMetadata, Says, Sender } from '@baori/contract'

import { isObject } from './openapi/schema.js'

type Declared = ConnectorMetadata['tools'][string]

/** Who a write addresses, as its package declares it: the addressee fields by role and the sender. */
export interface Addressees {
  readonly addresses?: Addresses
  readonly sender?: Sender
  /** Where a message holds its words, how they are marked up and what names its conversation. */
  readonly says?: Says
  /** An input whose words may reach a person, where the vendor's description does not show that they do. */
  readonly maySay?: string
}

/**
 * The input fields whose names say a write sends to or invites people. A write whose input holds
 * one of them at any depth declares who it addresses, an empty addresses when it addresses nobody.
 */
export const ADDRESSEE_NAMES: ReadonlySet<string> = new Set([
  'to',
  'To',
  'cc',
  'bcc',
  'replyTo',
  'reply_to',
  'attendees',
  'invitees',
  'recipients',
  'toRecipients',
  'ccRecipients',
  'bccRecipients',
  'replyToRecipients',
  'chat_id',
  'channel',
  'conversationId',
])

/** The addressee declaration of one package tool, the one source the build and the guard read. */
export function addresseesOf(declared: Declared): Addressees {
  return {
    ...(declared.addresses !== undefined && { addresses: declared.addresses }),
    ...(declared.sender !== undefined && { sender: declared.sender }),
  }
}

/** Where a message of one package tool holds its words, read by the build and the guard. */
export function saysOf({ says, maySay }: Declared): Pick<Addressees, 'says' | 'maySay'> {
  return { ...(says !== undefined && { says }), ...(maySay !== undefined && { maySay }) }
}

/** All a package tool declares of the people it writes to: who they are and where its words are. */
export const peopleOf = (declared: Declared): Addressees => ({
  ...addresseesOf(declared),
  ...saysOf(declared),
})

function inner(schema: unknown): unknown {
  if (!isObject(schema)) return undefined
  return isObject(schema.items) ? schema.items : schema
}

function propertiesOf(schema: unknown): Readonly<Record<string, unknown>> {
  const object = inner(schema)
  return isObject(object) && isObject(object.properties) ? object.properties : {}
}

/** Whether a dotted path names a field of an input schema, walking objects and lists alike. */
export function holdsPath(input: unknown, path: string): boolean {
  let at: unknown = input
  for (const name of path.split('.')) {
    const properties = propertiesOf(at)
    if (!Object.hasOwn(properties, name)) return false
    at = properties[name]
  }
  return true
}

/** The names of every field of an input schema at any depth, objects and lists alike. */
export function fieldNames(input: unknown): string[] {
  return Object.entries(propertiesOf(input)).flatMap(([name, schema]) => [
    name,
    ...fieldNames(schema),
  ])
}

const saysPaths = (says: Says | undefined): string[] =>
  says === undefined
    ? []
    : [says.field, says.markup, says.when?.field, ...(says.within ?? [])].filter(
        (path) => path !== undefined,
      )

/** The dotted paths an addressee declaration names: each addressee field, a sender field and those of a message. */
export function declaredPaths({ addresses, sender, says, maySay }: Addressees): string[] {
  const field = sender !== undefined && 'field' in sender ? [sender.field] : []
  return [
    ...Object.keys(addresses ?? {}),
    ...field,
    ...saysPaths(says),
    ...(maySay === undefined ? [] : [maySay]),
  ]
}
