import type { Addresses, ConnectorMetadata, Sender } from '@baori/contract'

import { isObject } from './openapi/schema.js'

type Declared = ConnectorMetadata['tools'][string]

/** Who a write addresses, as its package declares it: the addressee fields by role and the sender. */
export interface Addressees {
  readonly addresses?: Addresses
  readonly sender?: Sender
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

/** The dotted paths an addressee declaration names: each addressee field and a sender field. */
export function declaredPaths({ addresses, sender }: Addressees): string[] {
  const field = sender !== undefined && 'field' in sender ? [sender.field] : []
  return [...Object.keys(addresses ?? {}), ...field]
}
