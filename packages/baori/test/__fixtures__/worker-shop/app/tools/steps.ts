import { z } from 'zod'

import { AiStep, Approval, CodeStep, Notification } from '../../../../../src/index.js'

export class SortTicket extends AiStep {
  override readonly input = z.strictObject({ subject: z.string() })
  override readonly output = z.object({ kind: z.string() })
}

export class Unfaked extends AiStep {
  override readonly input = z.strictObject({ subject: z.string() })
  override readonly output = z.object({ kind: z.string() })
}

export class Nested extends AiStep {
  override readonly key = 'kind'
  override readonly input = z.strictObject({ subject: z.string() })
  override readonly output = z.object({ kind: z.string() })
}

export class Doubles extends CodeStep {
  override readonly output = z.object({ doubled: z.number() })

  override run(input: { readonly total: number }): unknown {
    if (input.total < 0) throw new RangeError('no negative totals')
    return { doubled: input.total * 2 }
  }
}

export class NoBody extends CodeStep {
  override readonly output = z.object({ none: z.number() })
}

interface Seen {
  readonly input: { readonly orderId: string; readonly total: number }
}

export class Ask extends Approval {
  override readonly key = 'ask'
  override readonly canChange = ['amount']

  override show(c: Seen): { orderId: string; amount: number } {
    return { orderId: c.input.orderId, amount: c.input.total }
  }
}

export class Bare extends Approval {
  override readonly approvers = ['lead']
  override readonly via = { email: true }
}

export class Told extends Notification {
  override message(c: Seen): string {
    return `Order ${c.input.orderId} is done`
  }
}
