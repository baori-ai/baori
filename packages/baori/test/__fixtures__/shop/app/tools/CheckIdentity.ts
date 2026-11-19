import { z } from 'zod'

import { Tool, type Ticket } from '../../../../../src/index.js'

/** A slow tool whose outside job sends no answer: the guard checks back every 5 minutes. */
export class CheckIdentity extends Tool {
  override readonly slow = true
  override readonly checkBack: string = '5m'
  override readonly input = z.strictObject({ personId: z.string() })
  override readonly output = z.object({ verified: z.boolean() })

  override check(_input: never, context: { readonly ticket: Ticket }): unknown {
    return context.ticket.url === '' ? undefined : { verified: true }
  }
}

/** A check-back every 30 seconds, under the one minute floor. */
export class CheckTooOften extends CheckIdentity {
  override readonly checkBack = '30s'
}

/** A check-back on a quick tool, which no ticket waits for. */
export class QuickCheck extends Tool {
  override readonly checkBack: string = '5m'
  override readonly input = z.strictObject({ personId: z.string() })
  override readonly output = z.object({ found: z.boolean() })
}
