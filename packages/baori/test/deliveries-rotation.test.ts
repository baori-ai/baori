// @obligation SV-35
import assert from 'node:assert/strict'
import { test } from 'node:test'

import { deliveriesOf } from '../src/compile/entries/deliveries.js'
import type { BaoriConfig } from '../src/index.js'

const now = new Date('2026-12-01T00:00:00Z')
const clock = (): Date => now
const at = (ms: number): string => new Date(now.getTime() + ms).toISOString()
const day = 24 * 60 * 60 * 1000

const hook = { url: 'https://hooks.example.com/baori', secret: 'CRM_HOOK_SECRET' }
const other = { url: 'https://erp.example.com/in', secret: 'ERP_HOOK_SECRET' }
const rotating = (previousSecret: string, previousUntil: string): Record<string, unknown> => ({
  ...hook,
  previousSecret,
  previousUntil,
})

const run = (deliveries: unknown): unknown => deliveriesOf({ deliveries } as BaoriConfig, clock)

const refused = (deliveries: unknown, code: string, words: RegExp): void => {
  assert.throws(
    () => run(deliveries),
    (error: unknown) => {
      const e = error as { code?: string; message?: string }
      return e.code === code && words.test(e.message ?? '')
    },
  )
}

// @obligation AC-25
void test('AC-25: a valid previous secret compiles with both fields kept', () => {
  const until = at(day)
  assert.deepEqual(run({ 'crm-hook': rotating('CRM_OLD_SECRET', until) }), {
    'crm-hook': { ...hook, previousSecret: 'CRM_OLD_SECRET', previousUntil: until },
  })
})

// @obligation AC-25
void test('AC-25: an address without a previous secret compiles as before', () => {
  assert.deepEqual(run({ 'crm-hook': hook }), { 'crm-hook': hook })
})

// @obligation AC-25
void test('AC-25: a reserved previous secret is refused', () => {
  refused(
    { 'crm-hook': rotating('BAORI_OLD', at(day)) },
    'delivery-secret-reserved',
    /previousSecret.*BAORI_/u,
  )
})

// @obligation AC-25
void test('AC-25: a previous secret shared with another address is refused', () => {
  refused(
    { 'crm-hook': rotating('ERP_HOOK_SECRET', at(day)), 'erp-hook': other },
    'delivery-secret-shared',
    /same secret/u,
  )
  refused(
    {
      'a-hook': rotating('OLD_SECRET', at(day)),
      'b-hook': { ...other, previousSecret: 'OLD_SECRET', previousUntil: at(day) },
    },
    'delivery-secret-shared',
    /previousSecret/u,
  )
})

// @obligation AC-25
void test('AC-25: a previous secret equal to the current secret is refused', () => {
  refused(
    { 'crm-hook': rotating('CRM_HOOK_SECRET', at(day)) },
    'delivery-secret-shared',
    /equal to its secret/u,
  )
})

// @obligation AC-25
void test('AC-25: previousUntil at the clock is refused as past', () => {
  refused(
    { 'crm-hook': rotating('CRM_OLD_SECRET', at(0)) },
    'delivery-bad-block',
    /not in the future/u,
  )
})

// @obligation AC-25
void test('AC-25: previousUntil one second after the clock compiles', () => {
  assert.notEqual(run({ 'crm-hook': rotating('CRM_OLD_SECRET', at(1000)) }), undefined)
})

// @obligation AC-25
void test('AC-25: previousUntil exactly 30 days ahead compiles', () => {
  assert.notEqual(run({ 'crm-hook': rotating('CRM_OLD_SECRET', at(30 * day)) }), undefined)
})

// @obligation AC-25
void test('AC-25: previousUntil one second past 30 days is refused', () => {
  refused(
    { 'crm-hook': rotating('CRM_OLD_SECRET', at(30 * day + 1000)) },
    'delivery-bad-block',
    /more than 30 days/u,
  )
})

// @obligation AC-25
void test('AC-25: one of previousSecret and previousUntil alone is refused', () => {
  refused(
    { 'crm-hook': { ...hook, previousSecret: 'CRM_OLD_SECRET' } },
    'delivery-bad-block',
    /both, or neither/u,
  )
  refused(
    { 'crm-hook': { ...hook, previousUntil: at(day) } },
    'delivery-bad-block',
    /both, or neither/u,
  )
})

// @obligation AC-25
void test('AC-25: a previousUntil that is not a date-time is refused', () => {
  refused(
    { 'crm-hook': rotating('CRM_OLD_SECRET', 'tomorrow') },
    'delivery-bad-block',
    /ISO date-time/u,
  )
})
