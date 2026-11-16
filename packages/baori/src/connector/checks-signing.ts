import { join } from 'node:path'

import { manifestAt } from '../connectors/package/package-reader.js'
import { finding, rules, type Finding } from './checks-shape.js'

const SCHEMES = ['stripe', 'slack', 'hmac-sha256', 'hubspot-v3', 'github', 'teams', 'ed25519']

interface Declared {
  readonly name?: unknown
  readonly baori?: { readonly env?: unknown; readonly webhook?: unknown }
}

function why(webhook: Record<string, unknown>, env: readonly unknown[]): string | undefined {
  const { signing, secret } = webhook
  if (typeof signing !== 'string' || !SCHEMES.includes(signing)) {
    const named =
      signing === undefined ? 'no signing scheme' : `the signing scheme ${JSON.stringify(signing)}`
    return `its webhook block names ${named}, and the guard verifies ${SCHEMES.join(', ')}. Name one of them.`
  }
  if (typeof secret !== 'string' || !env.includes(secret)) {
    return (
      `its webhook block reads the signing secret from ${String(secret)}, which its env does not list. ` +
      'Name the env key of the signing secret and list it under env.'
    )
  }
  return undefined
}

/**
 * The rule "events with no signing method": a package whose baori block has a webhook block names a
 * scheme the guard verifies and the env key of its signing secret, listed under env. Read as data.
 */
export function signingFindings(folder: string): Finding[] {
  const manifest = manifestAt(join(folder, 'package.json')) as Declared
  const webhook = manifest.baori?.webhook
  if (typeof webhook !== 'object' || webhook === null) return []
  const env = Array.isArray(manifest.baori?.env) ? (manifest.baori.env as unknown[]) : []
  const problem = why(webhook as Record<string, unknown>, env)
  const name = typeof manifest.name === 'string' ? manifest.name : folder
  return problem === undefined ? [] : [finding(rules.signing, { name }, problem)]
}
