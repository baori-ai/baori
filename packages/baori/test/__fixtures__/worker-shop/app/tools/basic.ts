import { z } from 'zod'

import { Tool, type Attempt } from '../../../../../src/index.js'
import { system } from '../fakes/system.js'

const orderInput = z.object({ orderId: z.string() })
const total = z.object({ total: z.number() })

export class FindOrder extends Tool {
  override readonly key = 'order'
  override readonly input = orderInput
  override readonly output = total

  override run({ orderId }: { readonly orderId: string }): unknown {
    return { total: orderId === 'big' ? 1000 : 140, stripped: 'by the schema' }
  }
}

export class ThrowsRead extends Tool {
  override readonly input = orderInput
  override readonly output = z.looseObject({})
  override run(): never {
    throw new RangeError('the shop is shut')
  }
}

export class BadOutputRead extends Tool {
  override readonly input = z.strictObject({})
  override readonly output = total

  override run(): unknown {
    return { total: 'lots' }
  }
}

export class FindsNothing extends Tool {
  override readonly input = z.strictObject({})
  override readonly output = total

  override run(): undefined {
    return undefined
  }
}

export class GivesNull extends Tool {
  override readonly input = z.strictObject({})
  override readonly output = total

  override run(): null {
    return null
  }
}

export class BigRead extends Tool {
  override readonly input = z.strictObject({})
  override readonly output = z.looseObject({})
  override run(): unknown {
    return { blob: 'x'.repeat(17 * 1024 * 1024) }
  }
}

export class GivesBigInt extends Tool {
  override readonly input = z.strictObject({})
  override readonly output = z.looseObject({})

  override run(): unknown {
    return { size: 1n }
  }
}

export class Backup extends Tool {
  override readonly input = orderInput
  override readonly output = total

  override run(): unknown {
    return { total: 1 }
  }
}

export class Faked extends Tool {
  override readonly input = z.strictObject({})
  override readonly output = total

  override run(): unknown {
    throw new Error('the real body of Faked ran')
  }
}

const paid = z.object({ effects: z.number(), operationId: z.string(), attempt: z.number() })

export class PayOnce extends Tool {
  override readonly access = 'write'
  override readonly input = z.strictObject({ amount: z.number() })
  override readonly output = paid

  override run(_input: { readonly amount: number }, { operationId, attempt }: Attempt): unknown {
    const id = operationId ?? 'none'
    if (attempt > 1 && system.has(id)) return { effects: 1, operationId: id, attempt }
    return { effects: system.pay(id), operationId: id, attempt }
  }

  override reconcile({ id }: { readonly id: string }): unknown {
    if (id === 'bad') return { effects: 'many' }
    if (id === 'throws') throw new RangeError('the provider is down')
    return id === 'known' ? { effects: 1, operationId: id, attempt: 1 } : undefined
  }
}

export class ThrowsWrite extends Tool {
  override readonly input = z.strictObject({})
  override readonly access = 'write'
  override readonly output = z.looseObject({})

  override run(): never {
    throw new RangeError('the card machine stopped halfway')
  }
}

export class BadOutputWrite extends Tool {
  override readonly input = z.strictObject({})
  override readonly access = 'write'
  override readonly output = total

  override run(): unknown {
    return { total: 'lots' }
  }
}

export class BigWrite extends Tool {
  override readonly input = z.strictObject({})
  override readonly access = 'write'
  override readonly output = z.looseObject({})

  override run(): unknown {
    return { blob: 'x'.repeat(17 * 1024 * 1024) }
  }
}

export class StartsCheck extends Tool {
  override readonly slow = true
  override readonly input = z.strictObject({})
  override readonly output = total

  override run(_: unknown, { ticket }: Attempt): unknown {
    if (ticket === undefined || !(ticket.deadline instanceof Date)) return { total: -1 }
    return ticket.url.includes('/tickets/') ? undefined : { total: -2 }
  }
}

export class ChecksAtOnce extends Tool {
  override readonly slow = true
  override readonly input = z.strictObject({})
  override readonly output = total

  override run(): unknown {
    return { total: 7 }
  }
}
