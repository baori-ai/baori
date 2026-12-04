// @obligation AC-905
// @obligation AC-906
import assert from 'node:assert/strict'
import { test } from 'node:test'

import { Agent, type AgentFlow } from '../src/index.js'
import { Flow } from '../src/flow/Flow.js'
import type { Start } from '../src/flow/context.js'
import { FindOrder } from './__fixtures__/shop/app/tools/FindOrder.js'
import { Shown } from './__fixtures__/shop/parts.js'

class Asking extends Agent {
  override flow(): AgentFlow {
    return this.approval(Shown).step(FindOrder)
  }
}

type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false

void test('AC-905: an agent whose flow starts this.approval(X).step(...) builds, the approval first', () => {
  const { nodes } = new Asking().flow().record()
  assert.deepEqual(
    nodes.map((node) => node.kind),
    ['approval', 'step'],
  )
})

/** tsc refuses the `same` line when the two chain types differ. */
void test('AC-906: Agent.approval returns the same chain type as Flow.approval', () => {
  const viaAgent = new Asking().approval(Shown)
  const viaFlow = new Flow<Start<Asking>, never>().approval(Shown)
  assert.equal(typeof viaAgent, typeof viaFlow)
  const same: Same<typeof viaAgent, typeof viaFlow> = true
  assert.equal(same, true)
})
