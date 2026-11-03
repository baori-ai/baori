import type { Otherwise } from '../flow/nodes.js'

/** The built-in fallback that hands the run to a team: .orUse(HandOver.to('finance')). */
export const HandOver = {
  to(team: string): Otherwise {
    return { action: 'handover', to: team }
  },
} as const
