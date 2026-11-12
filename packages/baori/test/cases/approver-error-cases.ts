import type { CatalogCode } from '../../src/index.js'
import { compileApprovers } from '../../src/approvers/compile-approvers.js'
import { defineApprovers, takeApprovers } from '../../src/approvers/define-approvers.js'

const sources = { connections: { format: 1 as const, connections: {} }, packages: [] }

/** The catalog cases of config/approvers.ts. */
export const approverCases: readonly (readonly [CatalogCode, string, () => Promise<unknown>])[] = [
  [
    'approvers-outside-file',
    'defineApprovers in a file other than config/approvers.ts',
    async (): Promise<unknown> => {
      await Promise.resolve()
      defineApprovers({ sara: { slack: 'U01' } })
      return takeApprovers('config/connections.ts')
    },
  ],
  [
    'approver-bad-entry',
    'an approver naming a channel no connection declares',
    async (): Promise<unknown> => {
      await Promise.resolve()
      return compileApprovers({ sara: { slack: 'U01' } }, sources)
    },
  ],
]
