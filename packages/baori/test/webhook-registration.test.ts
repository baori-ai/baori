import assert from 'node:assert/strict'
import { test } from 'node:test'

import { connectCommand } from '../src/cli/connections/connect-command.js'
import type { WebhookState } from '../src/cli/connections/webhook-register.js'
import { webhookPlans } from '../src/webhooks/registration.js'
import { keep } from './cli-support.js'
import { ADDRESS, EVENTS, PUBLIC, SCOPE, project, seams, vendor } from './webhooks/support.js'

void test('AC-43, TD-01M7GM4D6T41KXPF1BPPAGWH0D: connect-registers-webhook-without-duplicate, and doctor shows it registered', async () => {
  const { root, drop } = project()
  try {
    const fake = vendor()
    const first = keep(root)
    assert.equal(
      await connectCommand({ connection: 'billing', console: PUBLIC }, first, seams(fake.ask)),
      0,
    )
    const again = keep(root)
    assert.equal(
      await connectCommand({ connection: 'billing', console: PUBLIC }, again, seams(fake.ask)),
      0,
    )
    assert.deepEqual(fake.asked, [
      `register billing ${ADDRESS} ${EVENTS.join(',')}`,
      `register billing ${ADDRESS} ${EVENTS.join(',')}`,
    ])
    assert.equal(fake.held.size, 1)
    assert.ok(first.lines.includes(`● billing: webhook registered at ${ADDRESS}`))
    assert.ok(first.lines.some((line) => line.includes('kept in .env as STRIPE_WEBHOOK_SECRET')))
    assert.ok(!again.lines.some((line) => line.includes('kept in .env')))
    const plans = webhookPlans(root)
    assert.equal(
      plans.find((plan) => plan.connection === 'billing')?.registration?.api?.secret,
      'secret',
    )
  } finally {
    drop()
  }
})

void test('AC-42: connect says the issued secret was kept and the old value moved to _PREVIOUS', async () => {
  const { root, drop } = project('STRIPE_WEBHOOK_SECRET=whsec_planted-old\n')
  try {
    const io = keep(root)
    await connectCommand({ connection: 'billing', console: PUBLIC }, io, seams(vendor().ask))
    const said = io.lines.join('\n')
    assert.match(said, /any value it held moved to STRIPE_WEBHOOK_SECRET_PREVIOUS/u)
    assert.doesNotMatch(said, /whsec_planted-old/u)
  } finally {
    drop()
  }
})

void test('AC-44: a registration missing an event or at an old address is drift, and a refusal names the scope', async () => {
  const { root, drop } = project()
  try {
    const drift: WebhookState = {
      state: 'drift',
      missing: ['charge.refunded'],
      oldAddress: 'https://old.example/webhooks/billing',
    }
    const io = keep(root)
    const code = await connectCommand(
      { connection: 'billing', console: PUBLIC },
      io,
      seams(vendor({ register: drift }).ask),
    )
    assert.equal(code, 1)
    assert.ok(
      io.lines.includes(
        `○ billing: webhook drift, missing charge.refunded and sent to the old address https://old.example/webhooks/billing. Run baori connect billing --console ${PUBLIC} to register it.`,
      ),
    )
    const refused = keep(root)
    const scope: WebhookState = { state: 'refused', status: 403, scope: SCOPE }
    await connectCommand(
      { connection: 'billing', console: PUBLIC },
      refused,
      seams(vendor({ register: scope }).ask),
    )
    assert.ok(
      refused.lines.some((line) => line.includes(`credential needs ${SCOPE}. Nothing was saved.`)),
    )
  } finally {
    drop()
  }
})

void test('AC-45: a failed registration, or a vendor with no registration API, prints the exact address and events to paste', async () => {
  const { root, drop } = project()
  try {
    const failed = keep(root)
    const broken: WebhookState = { state: 'failed', status: 500, reason: 'the vendor answered 500' }
    const code = await connectCommand(
      { connection: 'billing', console: PUBLIC },
      failed,
      seams(vendor({ register: broken }).ask),
    )
    assert.equal(code, 1)
    assert.ok(failed.lines.includes(`    Address: ${ADDRESS}`))
    assert.ok(failed.lines.includes(`    Events: ${EVENTS.join(', ')}`))
    const manual = keep(root)
    const fake = vendor()
    assert.equal(
      await connectCommand({ connection: 'shop', console: PUBLIC }, manual, seams(fake.ask)),
      0,
    )
    assert.deepEqual(fake.asked, [])
    assert.ok(manual.lines.includes(`    Address: ${PUBLIC}/webhooks/shop`))
    assert.ok(manual.lines.includes('    Events: order.created'))
    assert.ok(manual.lines.some((line) => line.includes('WooCommerce holds one topic per webhook')))
    const unnamed = keep(root)
    assert.equal(await connectCommand({ connection: 'billing' }, unnamed, seams(fake.ask)), 1)
    assert.match(unnamed.errors.join('\n'), /--console/u)
    assert.ok(
      unnamed.lines.includes(
        "    Address: <the guard's public address, set with --console>/webhooks/billing",
      ),
    )
  } finally {
    drop()
  }
})
