import { approversOutsideFile } from '../errors/config/approvers.js'

/**
 * One approver: the roles they answer for, their user id in each channel connection by name, their
 * address in each mail connection by name, their
 * subject at each issuer config/signin.ts names, under users, and operator: true when a console
 * session signed in as them may use the operator controls. personalData: true lets that session show, erase and
 * correct a person's records, each after a fresh sign-in; operator never implies it.
 */
export interface ApproverSpec {
  readonly roles?: readonly string[]
  readonly users?: Readonly<Record<string, string>>
  readonly operator?: boolean
  readonly personalData?: boolean
  readonly [connection: string]:
    string | boolean | readonly string[] | Readonly<Record<string, string>> | undefined
}

/** Approvers by identity, the name an approval slot or a role names. */
export type ApproverSpecs = Readonly<Record<string, ApproverSpec>>

/** The one file approvers are declared in. */
const approversFile = 'config/approvers.ts'

const recorded: ApproverSpecs[] = []

/**
 * Declares who may answer an approval from a channel, in config/approvers.ts: per identity, its
 * roles and its user id in each channel connection, such as slack: 'U01SUPPORT1', and the address
 * its approval emails go to under a mail connection, such as mail: 'sara@shop.example'. A user id is
 * matched exactly and never taken from a display name or an email.
 */
export function defineApprovers<const T extends ApproverSpecs>(approvers: T): T {
  recorded.push(approvers)
  return approvers
}

/** The approvers a config file declared, refused outside config/approvers.ts, none when it declared none. */
export function takeApprovers(file: string): ApproverSpecs | undefined {
  const calls = recorded.splice(0)
  if (calls.length === 0) return undefined
  if (file !== approversFile) throw approversOutsideFile(file)
  return Object.assign({}, ...calls) as ApproverSpecs
}
