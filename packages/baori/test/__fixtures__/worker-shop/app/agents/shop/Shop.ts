import { z } from 'zod'

import { Agent, step, type AgentFlow } from '../../../../../../src/index.js'
import * as attacks from '../../tools/attacks.js'
import * as basic from '../../tools/basic.js'
import { Disconnects } from '../../tools/disconnects.js'
import * as sealed from '../../tools/sealed.js'
import { Ask, Bare, Doubles, NoBody, Unfaked, SortTicket, Told } from '../../tools/steps.js'
import Inner from '../inner/Inner.js'

const anything = { what: 'nothing' }

function opening(agent: Shop) {
  return agent
    .step(SortTicket)
    .as('sorted')
    .step(Unfaked)
    .as('noFake')
    .optional()
    .with((c) => ({ subject: c.input.subject }))
    .parallel('lookups', [
      step(basic.FindOrder).with((c: { input: { orderId: string } }) => ({
        orderId: c.input.orderId,
      })),
      step(basic.FindsNothing).optional(),
    ])
    .step(Inner)
    .with((c) => ({ subject: c.input.subject }))
    .step(Doubles)
    .with((c) => ({ total: c.input.total }))
    .step(NoBody)
    .optional()
    .with(() => ({}))
}

function reads(flow: ReturnType<typeof opening>) {
  return flow
    .step(basic.ThrowsRead)
    .optional()
    .orUse(basic.Backup)
    .with((c) => ({ orderId: c.input.orderId }))
    .step(basic.BadOutputRead)
    .optional()
    .step(basic.GivesNull)
    .optional()
    .step(basic.GivesBigInt)
    .optional()
    .step(basic.BigRead)
    .optional()
    .step(basic.Faked)
    .optional()
}

function sealedLines(flow: ReturnType<typeof reads>) {
  return flow
    .step(sealed.TriesIt)
    .optional()
    .with(() => anything)
    .step(sealed.Reports)
    .optional()
    .step(sealed.InScratch)
    .optional()
    .with(() => ({}))
    .step(attacks.Held)
    .optional()
    .step(attacks.Release)
    .optional()
    .step(sealed.Exits)
    .optional()
    .step(sealed.LeavesTimer)
    .optional()
    .step(sealed.Spins)
    .optional()
    .step(Disconnects)
    .optional()
    .step(attacks.Attacks)
    .optional()
    .step(sealed.DeniedWrite)
    .optional()
    .with(() => anything)
}

function writes(flow: ReturnType<typeof sealedLines>) {
  return flow
    .step(basic.ThrowsWrite)
    .optional()
    .step(basic.BadOutputWrite)
    .optional()
    .step(basic.BigWrite)
    .optional()
    .step(NoBody)
    .as('givesText')
    .optional()
    .with(() => ({}))
    .when('it has a subject', (c) => c.input.subject)
    .step(NoBody)
    .as('givesPromise')
    .optional()
    .with(() => ({}))
    .when('it is vip soon', (c) => Promise.resolve(c.input.vip))
    .step(NoBody)
    .as('givesNothing')
    .optional()
    .with(() => ({}))
    .when('it is vip', (c) => c.input.vip)
}

function mappings(flow: ReturnType<typeof writes>) {
  return flow
    .step(NoBody)
    .as('handsOutWhole')
    .optional()
    .with((c) => ({ all: c.input }))
    .step(NoBody)
    .as('spreads')
    .optional()
    .with((c) => ({ ...c.input }))
    .step(NoBody)
    .as('walksLines')
    .optional()
    .with((c) => ({ amounts: c.input.lines.map((line) => line.amount) }))
    .step(NoBody)
    .as('readsLine')
    .optional()
    .with((c) => ({ first: c.input.lines[0]?.amount }))
    .step(NoBody)
    .as('tests')
    .optional()
    .with((c) => ({ has: 'vip' in c.input }))
}

function closing(flow: ReturnType<typeof mappings>) {
  return flow
    .stopUnless('it is not the clock', (c) => c.input.total > 0)
    .approval(Bare)
    .when('the whole order', (c) => c.input)
    .approval(Ask)
    .when((c) => c.input.total > 100)
    .step(basic.PayOnce)
    .with((c) => ({ amount: c.input.orderId === 'clock' ? Date.now() : c.ask.amount }))
    .notify(Told)
}

export default class Shop extends Agent {
  override readonly input = z.strictObject({
    orderId: z.string(),
    total: z.number(),
    subject: z.string(),
    lines: z.array(z.object({ amount: z.number() })),
    vip: z.boolean().optional(),
  })
  override readonly output = z.object({ subject: z.string(), total: z.number() })

  override flow(): AgentFlow {
    return closing(mappings(writes(sealedLines(reads(opening(this)))))).output((c) => ({
      subject: c.input.subject,
      total: c.input.total,
    }))
  }
}
