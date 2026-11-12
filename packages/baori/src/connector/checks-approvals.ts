import { finding, rules, type Checked, type Finding } from './checks-shape.js'

/**
 * The approval channel rule: a package that declares an approval channel signs the answers it
 * sends with a webhook block, and lists every scope the channel needs among its scopes.
 */
export function approvalFindings({ name, block }: Checked): Finding[] {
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
