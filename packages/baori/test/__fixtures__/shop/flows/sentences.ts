import { z } from 'zod'

import { type AgentFlow, Approval, CodeStep, step } from '../../../../src/index.js'
import { Base } from '../base.js'
import { Assist } from '../helper.js'
import { FindOrder } from '../app/tools/FindOrder.js'
import { PayLater } from '../app/tools/PayLater.js'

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
  override readonly approvers = ['sara.Lee@acme.example']
}
class Written extends Asked {
  override readonly approvers = ['a']
  override readonly title = 'The lead signs off'
}
class Timed extends Approval {}
class Lone extends Approval {}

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

/** A fixture flow as a class of its own name. */
export function flowed(name: string, build: (base: Base) => AgentFlow): typeof Base {
  const cls = class extends Base {
    override flow(): AgentFlow {
      return build(this)
    }
  }
  return Object.defineProperty(cls, 'name', { value: name })
}

const asking = (name: string, approval: new () => Approval, days?: number): typeof Base =>
  flowed(name, (base) => {
    const asked = base.step(FindOrder).approval(approval as never)
    return (days === undefined ? asked : asked.withinADay())
      .step(PayLater)
      .with((c) => ({ orderId: c.order.id, amount: c.order.total }))
  })

const asksWhen = (name: string, approval: new () => Approval): typeof Base =>
  flowed(name, (base) =>
    base
      .step(FindOrder)
      .approval(approval as never)
      .when((c) => c.order.total > 5)
      .step(PayLater)
      .with((c) => ({ orderId: c.order.id, amount: c.order.total })),
  )

export const OneApprover = asking('OneApprover', One)
export const TwoApprovers = asking('TwoApprovers', Two)
export const OneOfTwo = asking('OneOfTwo', AnyOfTwo)
export const OneOfThree = asking('OneOfThree', AnyOfThree)
export const SomeOfThree = asking('SomeOfThree', TwoOfThree)
export const AddressFirst = asking('AddressFirst', Mailed)
export const WrittenTitle = asking('WrittenTitle', Written)
export const FromManifest = asking('FromManifest', Timed)
export const WithinADay = asking('WithinADay', One, 1)
export const MailedApprover = asksWhen('MailedApprover', Mailed)
export const WrittenTitleWhen = asksWhen('WrittenTitleWhen', Written)
export const UnreadableBeforeNoApprovers = flowed('UnreadableBeforeNoApprovers', (base) =>
  base
    .step(FindOrder)
    .approval(Lone)
    .when(() => true)
    .step(PayLater)
    .with((c) => ({ orderId: c.order.id, amount: c.order.total })),
)

const grouping = (name: string, entries: () => readonly unknown[]): typeof Base =>
  flowed(name, (base) => base.parallel('group', entries() as never).step(FindOrder))

const order = () => step(LookUpTheOrder)
const customer = () => step(LookUpTheCustomer)
const price = () => step(LookUpThePrice)
export const NoEntries = grouping('NoEntries', () => [])
export const OneEntry = grouping('OneEntry', () => [order()])
export const TwoEntries = grouping('TwoEntries', () => [order(), customer()])
export const ThreeEntries = grouping('ThreeEntries', () => [order(), price(), customer()])
export const NothingShared = grouping('NothingShared', () => [order(), step(Untitled)])
export const SameTitles = grouping('SameTitles', () => [order(), step(Same)])
export const KeepsCapitals = grouping('KeepsCapitals', () => [step(Untitled), step(Shout)])
export const TitledGroup = flowed('TitledGroup', (base) =>
  base.parallel('group', [order(), customer()]).title('Gather').step(FindOrder),
)

export const TriesOne = flowed('TriesOne', (base) => base.step(FindOrder).tries(1))
export const TriesTwo = flowed('TriesTwo', (base) => base.step(FindOrder).tries(2))
export const DefaultRetry = flowed('DefaultRetry', (base) => base.step(FindOrder))
const fallingBack = (base: Base) => base.step(FindOrder).step(Untitled)
export const WithFallback = flowed('WithFallback', (base) =>
  fallingBack(base).orUse(LookUpTheOrder),
)
export const CapitalsFallback = flowed('CapitalsFallback', (base) => fallingBack(base).orUse(Shout))
export const TriesAndFallback = flowed('TriesAndFallback', (base) =>
  base.step(FindOrder).tries(2).orUse(LookUpTheOrder),
)
export const CodeStepTries = flowed('CodeStepTries', (base) =>
  fallingBack(base).tries(2).orUse(LookUpTheOrder),
)
export const SubAgentTries = flowed('SubAgentTries', (base) => base.step(Assist).tries(2))
export const TitleBesideBoth = flowed('TitleBesideBoth', (base) =>
  fallingBack(base).tries(2).orUse(LookUpTheOrder).title('Mine'),
)
export const SubAgentFallback = flowed('SubAgentFallback', (base) =>
  base.step(Assist).orUse(LookUpTheOrder),
)
export const DuplicateWithTries = flowed('DuplicateWithTries', (base) =>
  base.step(FindOrder).tries(2).step(FindOrder),
)
export const RefusedWhenWithFallback = flowed('RefusedWhenWithFallback', (base) =>
  fallingBack(base)
    .orUse(LookUpTheOrder)
    .when(() => true),
)
