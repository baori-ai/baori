import type { Entries } from '@baori/contract'

import { openRouteTarget } from '../../errors/entries.js'
import type { CompileWarning } from '../unused.js'

/** The one target an open route may be built for: dev on this machine. */
export const localTarget = 'localhost'

/**
 * Warns for each open route on the localhost target; for any other target an open route stops the
 * build, since none is accepted only from this machine.
 */
export function openRouteWarnings(entries: Entries, target: string): CompileWarning[] {
  const open = entries.routes.filter((route) => route.public)
  const [first] = open
  if (first !== undefined && target !== localTarget) throw openRouteTarget(first, target)
  return open.map(({ kind, address, agent, file }) => ({
    file,
    message: `the ${kind} route ${address} to ${agent} is public: anyone on this machine may call it with no key`,
  }))
}
