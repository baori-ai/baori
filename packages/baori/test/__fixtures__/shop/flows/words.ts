import { z } from 'zod'

import { CodeStep, step } from '../../../../src/index.js'
import { Assist } from '../helper.js'
import { Guess, Loud } from '../parts.js'
import { FindOrder } from '../app/tools/FindOrder.js'
import { FindPerson } from '../app/tools/FindPerson.js'
import { flowed } from './sentences.js'

class Check extends CodeStep {
  override readonly key = 'check'
  override readonly output = z.object({
    clean: z.boolean().meta({ description: 'it looks clean' }),
    blank: z.boolean().meta({ description: ' ' }),
    ok: z.boolean(),
    note: z.string().meta({ description: 'a note' }),
    total: z.number(),
  })
}

class Flag extends CodeStep {
  override readonly key = 'flag'
  override readonly output = z.object({ flag: z.boolean() })
}

export const DescribedGate = flowed('DescribedGate', (base) =>
  base.step(Check).stopUnless((c) => c.check.clean),
)
export const PlainBooleanGate = flowed('PlainBooleanGate', (base) =>
  base.step(Check).stopUnless((c) => c.check.ok),
)
export const BlankDescribedGate = flowed('BlankDescribedGate', (base) =>
  base.step(Check).stopUnless((c) => c.check.blank),
)
export const DescribedStringGate = flowed('DescribedStringGate', (base) =>
  base.step(Check).stopUnless((c) => c.check.note),
)
export const NegatedDescribedGate = flowed('NegatedDescribedGate', (base) =>
  base.step(Check).stopUnless((c) => !c.check.clean),
)
export const NegatedStringGate = flowed('NegatedStringGate', (base) =>
  base.step(Check).stopUnless((c) => !c.check.note),
)
export const DescribedPartGate = flowed('DescribedPartGate', (base) =>
  base.step(Check).stopUnless((c) => c.check.clean && c.check.ok),
)
export const OneSegmentGate = flowed('OneSegmentGate', (base) =>
  base
    .step(Flag)
    .stopUnless((c) => c.flag)
    .step(FindOrder),
)
export const NegatedOneSegmentGate = flowed('NegatedOneSegmentGate', (base) =>
  base
    .step(Flag)
    .stopUnless((c) => !c.flag)
    .step(FindOrder),
)

const large = (base: Parameters<Parameters<typeof flowed>[1]>[0]) =>
  base.step(FindOrder).stopUnless((c) => c.order.total > 1)

export const TitledGate = flowed('TitledGate', (base) =>
  large(base).orHandOver('fraud-team').title('Keep it small'),
)
export const HandOverGate = flowed('HandOverGate', (base) => large(base).orHandOver('fraud-team'))
export const LabelledHandOverGate = flowed('LabelledHandOverGate', (base) =>
  base
    .step(FindOrder)
    .stopUnless('it is large', (c) => c.order.total > 1)
    .orHandOver('fraud-team'),
)
export const OrStopGate = flowed('OrStopGate', (base) => large(base).orStop('too small'))
export const PlainGate = flowed('PlainGate', large)
export const UnreadableGate = flowed('UnreadableGate', (base) =>
  base.step(FindOrder).stopUnless((c) => c.order.total + 1 > 2),
)
export const MixedWithBrackets = flowed('MixedWithBrackets', (base) =>
  base.step(FindOrder).stopUnless((c) => c.order.total > 1 && (c.order.id || c.order.total)),
)
export const EscapedString = flowed('EscapedString', (base) =>
  base.step(FindOrder).stopUnless((c) => c.order.id === 'a\nb'),
)
export const OptionalRead = flowed('OptionalRead', (base) =>
  base
    .parallel('group', [step(FindOrder), step(FindPerson).optional()])
    .stopUnless((c) => !c.order.id || c.person?.name),
)

const outside = { limit: 1 }
const big = (total: number): boolean => total > outside.limit
const limit = (): number => outside.limit

const refused: Readonly<Record<string, (c: { order: { total: number } }) => unknown>> = {
  Nothing: () => true,
  Helper: (c: { order: { total: number } }) => big(c.order.total),
  Block: (c: { order: { total: number } }) => {
    return c.order.total > 1
  },
  Plain: function (c: { order: { total: number } }) {
    return c.order.total > 1
  },
  Closure: (c: { order: { total: number } }) => c.order.total > outside.limit,
  CallRight: (c: { order: { total: number } }) => c.order.total > limit(),
}

const asked = (name: string): ((c: { order: { total: number } }) => unknown) =>
  refused[name] ?? (() => true)
const unlabelled = (name: string) =>
  flowed(`Unlabelled${name}`, (base) => base.step(FindOrder).step(Flag).when(asked(name)))
const labelled = (name: string) =>
  flowed(`Labelled${name}`, (base) => base.step(FindOrder).step(Flag).when('in words', asked(name)))

export const UnlabelledNothing = unlabelled('Nothing')
export const UnlabelledHelper = unlabelled('Helper')
export const UnlabelledBlock = unlabelled('Block')
export const UnlabelledPlain = unlabelled('Plain')
export const UnlabelledClosure = unlabelled('Closure')
export const UnlabelledCallRight = unlabelled('CallRight')
export const LabelledNothing = labelled('Nothing')
export const LabelledHelper = labelled('Helper')
export const LabelledBlock = labelled('Block')
export const LabelledPlain = labelled('Plain')
export const LabelledClosure = labelled('Closure')
export const LabelledCallRight = labelled('CallRight')
export const AiStepTries = flowed('AiStepTries', (base) =>
  base.step(FindOrder).step(Guess).tries(2),
)
export const UnreadableNotify = flowed('UnreadableNotify', (base) =>
  base
    .step(FindOrder)
    .notify(Loud)
    .when(() => true),
)
export const UnreadableSubAgent = flowed('UnreadableSubAgent', (base) =>
  base.step(Assist).when(() => true),
)
