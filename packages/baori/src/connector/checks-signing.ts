import { join } from 'node:path'

import { manifestAt } from '../connectors/package/package-reader.js'
import { finding, rules, type Finding } from './checks-shape.js'

const SCHEMES = [
  'stripe',
  'slack',
  'hmac-sha256',
  'hubspot-v3',
  'github',
  'teams',
  'ed25519',
  'hint',
  'twilio',
  'secret-header',
]

interface Declared {
  readonly name?: unknown
  readonly baori?: { readonly env?: unknown; readonly webhook?: unknown; readonly tools?: unknown }
}

type Tools = Readonly<Record<string, { readonly access?: unknown } | undefined>>

function hintWhy(webhook: Record<string, unknown>, tools: Tools): string | undefined {
  const { fetch, secret } = webhook
  if (secret !== undefined) {
    return 'its webhook block names a signing secret for the hint scheme, which is never signed. Leave secret out.'
  }
  if (typeof fetch !== 'string' || tools[fetch]?.access !== 'read') {
    return (
      `its hint webhook fetches with ${String(fetch)}, which is not a read tool of the package. ` +
      'Name the read tool that fetches the item a notice names.'
    )
  }
  return undefined
}

function why(
  webhook: Record<string, unknown>,
  env: readonly unknown[],
  tools: Tools,
): string | undefined {
  const { signing, secret } = webhook
  if (typeof signing !== 'string' || !SCHEMES.includes(signing)) {
    const named =
      signing === undefined ? 'no signing scheme' : `the signing scheme ${JSON.stringify(signing)}`
    return `its webhook block names ${named}, and the guard verifies ${SCHEMES.join(', ')}. Name one of them.`
  }
  if (signing === 'hint') return hintWhy(webhook, tools)
  if (webhook.fetch !== undefined) {
    return `its webhook block names a fetch tool for the ${signing} scheme. Only the hint scheme fetches; leave fetch out.`
  }
  if (signing === 'secret-header' && typeof webhook.signatureHeader !== 'string') {
    return 'its webhook block names the secret-header scheme and no signatureHeader. Name the header the sender puts the shared secret in.'
  }
  if (typeof secret !== 'string' || !env.includes(secret)) {
    return (
      `its webhook block reads the signing secret from ${String(secret)}, which its env does not list. ` +
      'Name the env key of the signing secret and list it under env.'
    )
  }
  return undefined
}

function toolsOf(tools: unknown): Tools {
  return typeof tools === 'object' && tools !== null ? (tools as Tools) : {}
}

/**
 * The rule "events with no signing method": a package whose baori block has a webhook block names a
 * scheme the guard verifies and the env key of its signing secret, listed under env, or the hint
 * scheme with no secret and a read tool of the package that fetches what a notice names. Read as data.
 */
export function signingFindings(folder: string): Finding[] {
  const manifest = manifestAt(join(folder, 'package.json')) as Declared
  const webhook = manifest.baori?.webhook
  if (typeof webhook !== 'object' || webhook === null) return []
  const env = Array.isArray(manifest.baori?.env) ? (manifest.baori.env as unknown[]) : []
  const problem = why(webhook as Record<string, unknown>, env, toolsOf(manifest.baori?.tools))
  const name = typeof manifest.name === 'string' ? manifest.name : folder
  return problem === undefined ? [] : [finding(rules.signing, { name }, problem)]
}
