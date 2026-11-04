import { z } from 'zod'

import { type AgentFlow, Approval, CodeStep, step } from '../../../../src/index.js'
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

class LookUpTheOrder extends CodeStep {
  override readonly key = 'first'
  override readonly title = 'Look up the order'
  override readonly output = z.object({ a: z.string() })
}
class LookUpTheCustomer extends CodeStep {
  override readonly key = 'second'
  override readonly title = 'Look up the customer, if you can'
  override readonly output = z.object({ b: z.string() })
}
class LookUpThePrice extends CodeStep {
  override readonly key = 'third'
  override readonly title = 'Look up the price'
  override readonly output = z.object({ c: z.string() })
}
class Same extends CodeStep {
  override readonly key = 'same'
  override readonly title = 'Look up the order'
  override readonly output = z.object({ d: z.string() })
}
class Shout extends CodeStep {
  override readonly key = 'shout'
  override readonly title = 'VIP check'
  override readonly output = z.object({ e: z.string() })
}
class Untitled extends CodeStep {
  override readonly output = z.object({ f: z.string() })
}

const grouping = (name: string, entries: () => readonly unknown[]): typeof Base => {
  const cls = class extends Base {
    override flow(): AgentFlow {
      return this.parallel('group', entries() as never).step(FindOrder)
    }
  }
  return Object.defineProperty(cls, 'name', { value: name })
}

export const NoEntries = grouping('NoEntries', () => [])
export const OneEntry = grouping('OneEntry', () => [step(LookUpTheOrder)])
export const TwoEntries = grouping('TwoEntries', () => [
  step(LookUpTheOrder),
  step(LookUpTheCustomer),
])
export const ThreeEntries = grouping('ThreeEntries', () => [
  step(LookUpTheOrder),
  step(LookUpThePrice),
  step(LookUpTheCustomer),
])
export const NothingShared = grouping('NothingShared', () => [step(LookUpTheOrder), step(Untitled)])
export const SameTitles = grouping('SameTitles', () => [step(LookUpTheOrder), step(Same)])
export const KeepsCapitals = grouping('KeepsCapitals', () => [step(Untitled), step(Shout)])

export class TitledGroup extends Base {
  override flow(): AgentFlow {
    return this.parallel('group', [step(LookUpTheOrder), step(LookUpTheCustomer)])
      .title('Gather')
      .step(FindOrder)
  }
}
