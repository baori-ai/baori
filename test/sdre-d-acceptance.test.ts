import assert from 'node:assert/strict'
import { test } from 'node:test'

import { checkApprovers } from '@baori/contract'

import { compileApprovers } from '../packages/baori/src/approvers/compile-approvers.js'
import type { ApproverSpecs } from '../packages/baori/src/approvers/define-approvers.js'
import { goProof } from './go-proofs/runner.js'

const server = (name: string): string => `internal/server/${name}`
const connector = (name: string): string => `cmd/connector/${name}`

const sources = { connections: { format: 1 as const, connections: {} }, packages: [] }

const sara = (more: Record<string, unknown>): ApproverSpecs => ({
  sara: { roles: ['support-lead'], users: { shop: '00u-sara' }, ...more },
})

// @obligation AC-14
void test(
  'AC-14: a marked person signed in inside the window gets operator controls, others are refused',
  goProof(server('TestAC14OperatorMarkGrantsControlsOnlyInsideTheWindow')),
)

// @obligation AC-14
void test(
  'AC-14: the typed operator key path still applies a control',
  goProof(server('TestAC14TypedOperatorKeyPathStillAppliesAControl')),
)

// @obligation AC-14
void test('AC-14: config/approvers.ts carries the operator mark into a valid approvers.json', () => {
  const marked = compileApprovers(sara({ operator: true }), sources)
  assert.equal(marked.people.sara?.operator, true)
  assert.equal(checkApprovers(marked).ok, true)
  const unmarked = compileApprovers(sara({ operator: false }), sources)
  assert.equal(unmarked.people.sara?.operator, undefined)
  assert.equal(compileApprovers(sara({}), sources).people.sara?.operator, undefined)
  const plain = compileApprovers({ sam: { roles: [], operator: true } }, sources)
  assert.deepEqual(plain.people.sam, { roles: [], channels: {}, operator: true })
  assert.throws(
    () => compileApprovers(sara({ operator: 'yes' }), sources),
    /gives operator a value that is not true or false/u,
  )
  const claimed = { format: 1, people: { sara: { roles: [], channels: {}, operator: 'yes' } } }
  assert.equal(checkApprovers(claimed).ok, false)
})

// @obligation AC-15
void test(
  'AC-15: a stale sign-in is sent to a fresh sign-in, back to the same page, with nothing applied',
  goProof(server('TestAC15StaleSignInIsSentToFreshSignIn')),
)

// @obligation AC-16
void test(
  'AC-16: each operator action is audited with the person and the action',
  goProof(server('TestAC16EachOperatorActionIsAudited')),
)

// @obligation AC-17
void test(
  'AC-17: the held policy check fails closed when a trust policy digest is declared',
  goProof(connector('TestAC17HeldCheckFailsClosedWhenADigestIsDeclared')),
)
