import { BuildError } from '../BuildError.js'

/** The catalog entries of config/approvers.ts. */
export const approverCodes = ['approvers-outside-file', 'approver-bad-entry'] as const

export function approversOutsideFile(file: string): BuildError {
  return new BuildError(
    'approvers-outside-file',
    `${file} calls defineApprovers. Declare approvers in config/approvers.ts only.`,
  )
}

export function badApprover(identity: string, why: string): BuildError {
  return new BuildError(
    'approver-bad-entry',
    `Approver ${identity} in config/approvers.ts ${why}. Fix the entry and build again.`,
  )
}
