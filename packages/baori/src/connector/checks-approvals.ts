import {
  ADDRESSEE_NAMES,
  addresseesOf,
  declaredPaths,
  fieldNames,
  holdsPath,
  saysOf,
} from '../connectors/addressees.js'
import { toolOf } from '../connectors/openapi/operations.js'
import { finding, rules, type Checked, type Finding } from './checks-shape.js'

function channelFindings({ name, block }: Checked): Finding[] {
  const declared = block.approvals
  if (declared === undefined) return []
  const found: Finding[] = []
  if (block.webhook === undefined) {
    const why =
      `it declares the approval channel ${declared.channel} with no webhook block, so its ` +
      'answers cannot be verified. Add webhook with the signing scheme and the secret key.'
    found.push(finding(rules.approvals, { name }, why))
  }
  for (const scope of declared.scopes.filter((one) => !block.scopes.includes(one))) {
    const why =
      `its approval channel needs the scope ${scope}, which its scopes do not list. ` +
      `Add ${scope} to scopes in the baori block.`
    found.push(finding(rules.approvals, { name }, why))
  }
  return found
}

function addresseeFinding(pack: Checked, tool: string): Finding | undefined {
  const declared = pack.block.tools[tool]
  const operation = pack.operations.find(({ shown }) => shown === declared?.operation)
  if (declared?.access !== 'write' || operation === undefined) return undefined
  const input = toolOf(pack.block.driver, tool, operation).input
  const about = { name: pack.name, tool }
  const stated = addresseesOf(declared)
  const missing = declaredPaths({ ...stated, ...saysOf(declared) }).find(
    (path) => !holdsPath(input, path),
  )
  if (missing !== undefined) {
    const why =
      `its addressee declaration names the input field ${missing}, which its operation ` +
      'does not take.'
    return finding(rules.addresses, about, why)
  }
  const named = fieldNames(input).find((field) => ADDRESSEE_NAMES.has(field))
  if (named === undefined || stated.addresses !== undefined) return undefined
  const why =
    `it is a write whose input field ${named} can name the people it sends to, with no ` +
    'addresses declaration, so an approval could not show them. Add addresses with the role ' +
    'of each such field and the sender, or addresses: {} when it addresses nobody.'
  return finding(rules.addresses, about, why)
}

/**
 * The addressee rule: every write whose input can name people it sends to or invites declares
 * them, and every field the declaration names is a field of its input.
 */
export function addresseeFindings(pack: Checked): Finding[] {
  return Object.keys(pack.block.tools)
    .sort()
    .flatMap((tool) => addresseeFinding(pack, tool) ?? [])
}

/**
 * What an approval rests on: a package that declares an approval channel signs the answers it
 * sends with a webhook block and lists every scope the channel needs among its scopes, and every
 * write that addresses people declares who.
 */
export function approvalFindings(pack: Checked): Finding[] {
  return [...channelFindings(pack), ...addresseeFindings(pack)]
}
