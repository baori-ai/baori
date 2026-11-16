import { z } from 'zod'

import { type AgentFlow, step, Tool } from '../../../../src/index.js'
import { Base } from '../base.js'
import { Shown } from '../parts.js'
import { FindOrder } from '../app/tools/FindOrder.js'
import { FindPerson } from '../app/tools/FindPerson.js'
import { PayBack } from '../app/tools/PayBack.js'

export class NeedsAmount extends Tool {
  override readonly key = 'refund'
  override readonly input = z.strictObject({ amount: z.number() })
  override readonly output = z.object({ done: z.boolean() })
}

export class NeedsTotalText extends Tool {
  override readonly key = 'check'
  override readonly input = z.strictObject({ total: z.string() })
  override readonly output = z.object({ done: z.boolean() })
}

export class Missing extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder).step(NeedsAmount)
  }
}

export class Ambiguous extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
      .approval(Shown)
      .step(PayBack)
      .with((c) => ({ orderId: c.order.id, amount: c.shown.amount }))
      .step(NeedsAmount)
  }
}

export class Mismatch extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder).step(NeedsTotalText)
  }
}

export class Later extends Base {
  override flow(): AgentFlow {
    return this.step(NeedsAmount)
      .with((c) => ({ amount: (c as unknown as { order: { total: number } }).order.total }))
      .step(FindOrder)
  }
}

/** A step whose key opens the sentence the guard gives too. */
export class LargeRefund extends Tool {
  override readonly key = 'largeRefund'
  override readonly input = z.strictObject({ amount: z.number() })
  override readonly output = z.object({ done: z.boolean() })
}

export class SiblingRead extends Base {
  override flow(): AgentFlow {
    return this.parallel('lookups', [
      step(FindOrder),
      step(LargeRefund).with((c) => ({
        amount: (c as unknown as { order: { total: number } }).order.total,
      })),
    ])
  }
}

export class ReadAfterGroup extends Base {
  override flow(): AgentFlow {
    return this.parallel('lookups', [step(FindOrder)])
      .step(LargeRefund)
      .with((c) => ({ amount: c.order.total }))
  }
}

export class Unknown extends Base {
  override flow(): AgentFlow {
    return this.step(NeedsAmount).with((c) => ({ amount: (c as unknown as { nope: number }).nope }))
  }
}

export class Extra extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder).with((c) => ({ orderId: c.input.orderId, more: 1 }))
  }
}

export class Short extends Base {
  override flow(): AgentFlow {
    return this.step(PayBack).with((c) => ({ orderId: c.input.orderId }))
  }
}

export class NoUnique extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
      .approval(Shown)
      .step(PayBack)
      .with((c) => ({ orderId: 'fixed', amount: c.shown.amount }))
  }
}

export class ByActor extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
      .with((c) => ({ orderId: `${c.actor.kind}-${c.input.orderId}` }))
      .step(FindPerson)
      .when((c) => c.actor.kind === 'api-key')
      .output((c) => ({ total: c.order.total }))
  }
}
