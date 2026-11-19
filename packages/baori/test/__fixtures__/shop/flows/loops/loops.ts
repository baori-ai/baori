import { z } from 'zod'

import { type AgentFlow, CodeStep, step, type LoopCtx } from '../../../../../src/index.js'
import { Base } from '../../base.js'
import { FindOrder } from '../../app/tools/FindOrder.js'

interface Line {
  readonly orderId: string
}

export class Gather extends CodeStep {
  override readonly key = 'batch'
  override readonly output = z.object({
    lines: z.array(z.object({ orderId: z.string() })),
    count: z.number(),
  })
}

export class Tally extends CodeStep {
  override readonly key = 'sum'
  override readonly output = z.object({ total: z.number() })
}

export class Itemised extends CodeStep {
  override readonly key = 'item'
  override readonly output = z.object({ n: z.number() })
}

const byLine = (c: LoopCtx<Line>) => ({ orderId: c.item.orderId })

const flows = {
  both: (base: Base) =>
    base
      .step(Gather)
      .each(
        'checked',
        (c) => c.batch.lines,
        () => [step(FindOrder).with(byLine)],
      )
      .keyedBy('orderId')
      .reduce(
        'running',
        (c) => c.batch.lines,
        { total: 0 },
        () => [step(Tally)],
      )
      .output((c) => ({ total: c.batch.count })),
  notList: (base: Base) =>
    base.step(Gather).each(
      'checked',
      (c) => c.batch.count as never,
      () => [step(FindOrder)],
    ),
  projectTool: (base: Base) => base.step(Gather).each('checked', FindOrder, () => [step(Tally)]),
  computed: (base: Base) =>
    base.step(Gather).each(
      'checked',
      (c) => c.batch.lines.slice(1),
      () => [step(FindOrder)],
    ),
  twoLoops: (base: Base) =>
    base
      .step(Gather)
      .each(
        'checked',
        (c) => c.batch.lines,
        () => [step(Tally)],
      )
      .each(
        'checked',
        (c) => c.batch.lines,
        () => [step(Tally)],
      ),
  itemKey: (base: Base) =>
    base.step(Gather).each(
      'checked',
      (c) => c.batch.lines,
      () => [step(Itemised)],
    ),
  readsItem: (base: Base) =>
    base.step(Gather).each(
      'checked',
      (c) => c.batch.lines,
      (item) => [step(FindOrder).title(item.orderId)],
    ),
}

type Name = keyof typeof flows

function looped(name: Name): typeof Base {
  const cls = class extends Base {
    override flow(): AgentFlow {
      return flows[name](this)
    }
  }
  return Object.defineProperty(cls, 'name', { value: name.charAt(0).toUpperCase() + name.slice(1) })
}

export const both = looped('both')
export const notList = looped('notList')
export const computed = looped('computed')
export const twoLoops = looped('twoLoops')
export const itemKey = looped('itemKey')
export const readsItem = looped('readsItem')
export const projectTool = looped('projectTool')
