import assert from 'node:assert/strict'
import { test } from 'node:test'

import { goTests } from './phase-i/go-proof.js'

// @obligation AC-62
// @obligation AC-69
// @obligation AC-107
void test('AC-62 AC-69 AC-107: a signed subject erase on the real connector road reaches every store of the real subject registry', () => {
  const wired = goTests('./cmd/connector/', '^TestAC62')
  assert.ok(wired.ok, wired.output)
  const guard = goTests('./cmd/guard/phasehwire/', '^TestAC62TheRoadsSubjectErase')
  assert.ok(guard.ok, guard.output)
  const people = goTests('./internal/egret/erase/', '^TestAC62')
  assert.ok(people.ok, people.output)
  const records = goTests('./internal/subjects/records/', '^TestAC69')
  assert.ok(records.ok, records.output)
})

// @obligation AC-65
// @obligation AC-66
void test('AC-65 AC-66: the erase route is mounted on the wired connector road and refuses with stable codes', () => {
  const wired = goTests('./cmd/connector/', '^TestAC6[56]')
  assert.ok(wired.ok, wired.output)
  const route = goTests('./internal/egret/erase/', '^TestAC6[56]')
  assert.ok(route.ok, route.output)
})

// @obligation AC-69
// @obligation AC-70
void test('AC-69 AC-70: server stores registered by the wiring are erased and the receipt names no person', () => {
  const guard = goTests('./cmd/guard/', '^TestAC69TheGuard')
  assert.ok(guard.ok, guard.output)
  const parts = goTests('./internal/egret/erase/', '^TestAC69')
  assert.ok(parts.ok, parts.output)
  const receipts = goTests('./internal/subjects/', '^TestAC(69|70)')
  assert.ok(receipts.ok, receipts.output)
})

// @obligation AC-67
// @obligation AC-68
void test('AC-67 AC-68: staged progress and per-environment walls are wired on the desired route', () => {
  const stages = goTests('./internal/egret/apply/', '^TestAC67')
  assert.ok(stages.ok, stages.output)
  const wired = goTests('./cmd/connector/', '^TestAC67TheWired')
  assert.ok(wired.ok, wired.output)
  const walls = goTests('./internal/egret/road/', '^TestAC68')
  assert.ok(walls.ok, walls.output)
})

// @obligation AC-74
void test('AC-74: guard serve passes the licence folder to the licence check', () => {
  const serve = goTests('./cmd/guard/', '^TestAC74GuardServe')
  assert.ok(serve.ok, serve.output)
})
