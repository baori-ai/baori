import { z } from 'zod'

import { type AgentFlow, AiStep, Approval, CodeStep, Tool } from '../../../../src/index.js'
import { Base } from '../base.js'
import { BrokenAssist, RichAssist, Roamer, RiskyAssist } from '../helper.js'
import { Hush, Plain, Quiet, Shown } from '../parts.js'
import { Misnamed } from '../app/tools/Misnamed.js'
import { Risky } from '../app/tools/Risky.js'
import { FarCall } from '../app/tools/FarCall.js'
import { FindOrder } from '../app/tools/FindOrder.js'
import { FindPerson } from '../app/tools/FindPerson.js'
import { MarkDone } from '../app/tools/MarkDone.js'
import { PayBack } from '../app/tools/PayBack.js'
import { PayLater } from '../app/tools/PayLater.js'

export class Hollow extends Tool {}
export class Dated extends Tool {
  override readonly input = z.strictObject({ at: z.date() })
}
export class Odd extends Tool {
  override readonly input = { type: 'object' } as never
}
export class Stranger extends Tool {
  override readonly input = z.strictObject({ orderId: z.string() })
  override readonly output = z.object({ ok: z.boolean() })
}
export class Writer extends Tool {
  override readonly access = 'write'
  override readonly input = z.strictObject({ orderId: z.string() })
  override readonly output = z.object({ ok: z.boolean() })
}
export class Unlisted extends AiStep {
  override readonly output = z.object({ a: z.string() })
}
export class Count extends CodeStep {
  override readonly output = z.object({ n: z.number() })
}
export class Lone extends Approval {}

const flows = {
  hollow: (base: Base) => base.step(Hollow),
  dated: (base: Base) => base.step(Dated),
  odd: (base: Base) => base.step(Odd),
  stranger: (base: Base) => base.step(Stranger),
  stray: (base: Base) => base.step(Unlisted),
  noWrite: (base: Base) => base.step(MarkDone),
  narrowed: (base: Base) =>
    base
      .step(FindOrder)
      .step(PayLater)
      .with((c) => ({ orderId: c.order.id, amount: 1 }))
      .step(Writer),
  widened: (base: Base) => base.step(FarCall),
  noApprovers: (base: Base) =>
    base
      .step(FindOrder)
      .approval(Lone)
      .step(PayLater)
      .with((c) => ({ orderId: c.order.id, amount: 1 })),
  noChannel: (base: Base) => base.step(FindOrder).notify(Quiet),
  notStep: (base: Base) => base.step(Plain as never),
  wide: (base: Base) => base.step(RiskyAssist),
  risky: (base: Base) => base.step(Risky),
  misnamed: (base: Base) => base.step(Misnamed),
  hush: (base: Base) => base.step(FindOrder).notify(Hush),
  rich: (base: Base) => base.step(RichAssist),
  roamer: (base: Base) => base.step(Roamer),
  fakeApproval: (base: Base) => base.step(FindOrder).approval(FindPerson as never),
  fakeNotify: (base: Base) => base.step(FindOrder).notify(FindPerson as never),
  broken: (base: Base) => base.step(BrokenAssist),
  dupKey: (base: Base) => base.step(FindOrder).step(FindOrder),
  dupId: (base: Base) => base.step(FindOrder).step(Count).as('order'),
  actorKey: (base: Base) => base.step(FindOrder).step(Count).as('actor'),
  twoWaits: (base: Base) => base.step(FindOrder).waitMinutes(1).waitMinutes(2),
  lonely: (base: Base) => base.step(FindOrder).approval(Shown),
  early: (base: Base) =>
    base
      .step(FindOrder)
      .step(PayBack)
      .with((c) => ({ orderId: c.order.id, amount: 1 })),
  misplaced: (base: Base) => base.step(FindOrder).waitMinutes(1).tries(2),
  noCondition: (base: Base) => base.step(FindOrder).stopUnless('a label', undefined as never),
  unreadable: (base: Base) => base.step(FindOrder).stopUnless(() => true),
  target: (base: Base) => base.step(FindOrder).onFailed().alert('somewhere'),
  badId: (base: Base) => base.step(FindOrder).as('not-an-id'),
}

type Name = keyof typeof flows

function ruled(name: Name): typeof Base {
  const cls = class extends Base {
    override flow(): AgentFlow {
      return flows[name](this)
    }
  }
  return Object.defineProperty(cls, 'name', { value: name.charAt(0).toUpperCase() + name.slice(1) })
}

export const hollow = ruled('hollow')
export const dated = ruled('dated')
export const odd = ruled('odd')
export const stranger = ruled('stranger')
export const stray = ruled('stray')
export const noWrite = ruled('noWrite')
export const narrowed = ruled('narrowed')
export const widened = ruled('widened')
export const noApprovers = ruled('noApprovers')
export const noChannel = ruled('noChannel')
export const notStep = ruled('notStep')
export const wide = ruled('wide')
export const risky = ruled('risky')
export const misnamed = ruled('misnamed')
export const hush = ruled('hush')
export const rich = ruled('rich')
export const roamer = ruled('roamer')
export const fakeApproval = ruled('fakeApproval')
export const fakeNotify = ruled('fakeNotify')
export const broken = ruled('broken')
export const dupKey = ruled('dupKey')
export const dupId = ruled('dupId')
export const actorKey = ruled('actorKey')
export const twoWaits = ruled('twoWaits')
export const lonely = ruled('lonely')
export const early = ruled('early')
export const misplaced = ruled('misplaced')
export const noCondition = ruled('noCondition')
export const unreadable = ruled('unreadable')
export const target = ruled('target')
export const badId = ruled('badId')
