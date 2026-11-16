import { z } from 'zod'

import { AiStep, Approval, CodeStep, Notification } from '../../../src/index.js'

export class SortTicket extends AiStep {
  override readonly key = 'kind'
  override readonly input = z.strictObject({ note: z.string() })
  override readonly output = z.object({ kind: z.enum(['refund', 'other']) })
}

export class WriteNote extends AiStep {
  override readonly key = 'text'
  override readonly model = 'pinned:model-1'
  override readonly output = z.object({ text: z.string(), words: z.number() })
}

export class Tally extends CodeStep {
  override readonly key = 'tally'
  override readonly output = z.object({ sum: z.number() })
}

export class Shown extends Approval {
  override readonly key = 'shown'

  override show(c: { readonly order: { readonly id: string; readonly total: number } }): {
    id: string
    amount: number
  } {
    return { id: c.order.id, amount: c.order.total }
  }
}

export class Plain extends Approval {}

export class Lead extends Approval {
  override readonly approvers = ['lead']
  override readonly count = 3
  override readonly via = { slack: '#leads' }
  override readonly canChange = ['amount']
}

export class Paid extends Notification {
  override message(c: { readonly payment: { readonly amount: number } }): string {
    return `Paid ${String(c.payment.amount)}`
  }
}

export class Quiet extends Notification {}

export class Hush extends Notification {
  override readonly dataClasses = ['secret' as const]
}

export class Loud extends Notification {
  override readonly via = { email: 'team@example.com' }
  override readonly dataClasses = ['public' as const]
}

export class Guess extends AiStep {
  override readonly output = z.object({ a: z.string(), b: z.string() })
}
