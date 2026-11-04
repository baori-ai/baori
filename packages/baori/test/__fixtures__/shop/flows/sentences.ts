import { type AgentFlow, Approval } from '../../../../src/index.js'
import { Base } from '../base.js'
import { FindOrder } from '../tools/FindOrder.js'
import { PayLater } from '../tools/PayLater.js'

class Asked extends Approval {
  override readonly via = { slack: '#leads' }
}

class One extends Asked {
  override readonly approvers = ['support-lead']
}
class Two extends Asked {
  override readonly approvers = ['support-lead', 'finance']
  override readonly count = 2
}
class AnyOfTwo extends Asked {
  override readonly approvers = ['a', 'b']
}
class AnyOfThree extends Asked {
  override readonly approvers = ['a', 'b', 'c']
}
class TwoOfThree extends Asked {
  override readonly approvers = ['a', 'b', 'c']
  override readonly count = 2
}
class Mailed extends Asked {
  override readonly approvers = ['Sara.Lee@acme.example']
}
class Written extends Asked {
  override readonly approvers = ['a']
  override readonly title = 'The lead signs off'
}
class Timed extends Approval {}
class Lone extends Approval {}

function asking(name: string, approval: new () => Approval): typeof Base {
  const cls = class extends Base {
    override flow(): AgentFlow {
      return this.step(FindOrder)
        .approval(approval as never)
        .step(PayLater)
        .with((c) => ({ orderId: c.order.id, amount: c.order.total }))
    }
  }
  return Object.defineProperty(cls, 'name', { value: name })
}

export const OneApprover = asking('OneApprover', One)
export const TwoApprovers = asking('TwoApprovers', Two)
export const OneOfTwo = asking('OneOfTwo', AnyOfTwo)
export const OneOfThree = asking('OneOfThree', AnyOfThree)
export const SomeOfThree = asking('SomeOfThree', TwoOfThree)
export const WrittenTitle = asking('WrittenTitle', Written)
export const FromManifest = asking('FromManifest', Timed)

export class WithinADay extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
      .approval(One)
      .withinADay()
      .step(PayLater)
      .with((c) => ({ orderId: c.order.id, amount: c.order.total }))
  }
}

export class MailedApprover extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
      .approval(Mailed)
      .when((c) => c.order.total > 5)
      .step(PayLater)
      .with((c) => ({ orderId: c.order.id, amount: c.order.total }))
  }
}

export class WrittenTitleWhen extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
      .approval(Written)
      .when((c) => c.order.total > 5)
      .step(PayLater)
      .with((c) => ({ orderId: c.order.id, amount: c.order.total }))
  }
}

export class UnreadableBeforeNoApprovers extends Base {
  override flow(): AgentFlow {
    return this.step(FindOrder)
      .approval(Lone)
      .when(() => true)
      .step(PayLater)
      .with((c) => ({ orderId: c.order.id, amount: c.order.total }))
  }
}
