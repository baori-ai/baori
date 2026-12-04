import assert from 'node:assert/strict'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { test } from 'node:test'

import { stateLines } from '../src/cli/connections/webhook-register.js'
import { doctorWebhooks, guardWebhooks, webhookRows } from '../src/cli/doctor/doctor-webhooks.js'
import { pasteLines, webhookPlans, type PastedPlan } from '../src/webhooks/registration.js'
import { NOW, PUBLIC, project, standIn } from './webhooks/support.js'

const plan: PastedPlan = {
  connection: 'billing',
  path: '/webhooks/billing',
  events: [],
  person: false,
}

void test('AC-45: every unheld state names what failed, saves nothing and gives the lines to paste', () => {
  const refused = stateLines(plan, { state: 'refused' }, PUBLIC)
  assert.match(refused[0] ?? '', /needs another scope\. Nothing was saved\./u)
  const failed = stateLines(plan, { state: 'failed' }, PUBLIC)
  assert.match(failed[0] ?? '', /failed, with no answer\. Nothing was saved\./u)
  assert.ok(failed.includes('    Events: every event it sends'))
  assert.ok(failed.some((line) => line.includes('declares no registration through the vendor API')))
  const person = pasteLines({ ...plan, person: true }, PUBLIC)
  assert.ok(person.some((line) => line.includes('signs in as a person')))
  const missing = stateLines(plan, { state: 'missing' }, `${PUBLIC}/`)
  assert.match(missing[0] ?? '', /webhook not registered/u)
  assert.ok(missing.includes(`    Address: ${PUBLIC}/webhooks/billing`))
})

void test('AC-44: drift at an old address alone names it, and a kept secret with no key says nothing more', () => {
  const moved = stateLines(plan, { state: 'drift', oldAddress: 'https://old.example/x' }, PUBLIC)
  assert.match(
    moved[0] ?? '',
    /webhook drift, sent to the old address https:\/\/old\.example\/x\./u,
  )
  assert.equal(stateLines(plan, { state: 'registered', stored: true }, PUBLIC).length, 1)
})

void test('AC-41: an end date that does not read ends the rotation, and a project with no build has no webhook rows', () => {
  const { root, drop } = project(
    'STRIPE_WEBHOOK_SECRET_PREVIOUS=x\nSTRIPE_WEBHOOK_SECRET_PREVIOUS_UNTIL=soon\n',
  )
  try {
    const line = doctorWebhooks({ root, environment: {}, now: NOW })
    assert.deepEqual(line?.rotations, [
      { key: 'STRIPE_WEBHOOK_SECRET', until: 'soon', state: 'ended' },
    ])
    const rows = webhookRows(line)
    assert.ok(!rows.includes("  Paste in the vendor's webhook settings for billing:"))
    assert.ok(
      rows.some((row) =>
        row.includes('run baori connect billing --console <address> on live mode to register it'),
      ),
    )
  } finally {
    drop()
  }
  const empty = mkdtempSync(join(tmpdir(), 'baori-webhooks-none-'))
  try {
    assert.deepEqual(webhookPlans(empty), [])
    assert.equal(doctorWebhooks({ root: empty, environment: {}, now: NOW }), undefined)
  } finally {
    rmSync(empty, { recursive: true, force: true })
  }
})

void test('AC-43: a project with no env file still reaches the guard, and a broken entries file names no webhook', async () => {
  const { root, drop } = project()
  try {
    rmSync(join(root, '.env'))
    const plans = webhookPlans(root)
    const states = await guardWebhooks(root, { plans, publicAddress: PUBLIC }, () =>
      Promise.resolve(standIn(root, '{"state":"missing"}')),
    )
    assert.deepEqual(states.get('billing /webhooks/billing'), { state: 'missing' })
    assert.equal(doctorWebhooks({ root, environment: {}, now: NOW })?.rotations.length, 0)
  } finally {
    drop()
  }
})
