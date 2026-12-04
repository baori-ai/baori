import assert from 'node:assert/strict'
import { readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import type { WebhookState } from '../src/cli/connections/webhook-register.js'
import { doctorCommand } from '../src/cli/doctor/doctor-command.js'
import { guardWebhooks } from '../src/cli/doctor/doctor-webhooks.js'
import { doctorFlagsOf } from '../src/cli/parse-flags.js'
import { webhookPlans } from '../src/webhooks/registration.js'
import { keep } from './cli-support.js'
import { NOW, PUBLIC, doctor, project, standIn } from './webhooks/support.js'

void test('AC-41: doctor warns while a previous signing secret is set, louder with no end date', async () => {
  const env = [
    'STRIPE_WEBHOOK_SECRET_PREVIOUS=whsec_planted-previous',
    'WOOCOMMERCE_WEBHOOK_SECRET_PREVIOUS=planted-woo-previous',
    'WOOCOMMERCE_WEBHOOK_SECRET_PREVIOUS_UNTIL=2026-11-20',
  ].join('\n')
  const { root, drop } = project(env)
  try {
    const lines = await doctor(root, ['--fakes'])
    const said = lines.join('\n')
    assert.match(
      said,
      /⚠ STRIPE_WEBHOOK_SECRET: WARNING, STRIPE_WEBHOOK_SECRET_PREVIOUS is set with no end date/u,
    )
    assert.match(
      said,
      /○ WOOCOMMERCE_WEBHOOK_SECRET: a rotation is in progress; .* until 2026-11-20/u,
    )
    assert.doesNotMatch(said, /planted/u)
    writeFileSync(join(root, '.env'), env.replace('2026-11-20', '2026-11-17T11:00:00Z'))
    assert.match(
      (await doctor(root, ['--fakes'])).join('\n'),
      /the rotation ended at 2026-11-17T11:00:00Z/u,
    )
  } finally {
    drop()
  }
})

void test('AC-44: doctor on live asks the guard the state of each registered webhook and shows by hand the others', async () => {
  const { root, drop } = project()
  try {
    const io = keep(root)
    const states = new Map<string, WebhookState>([
      ['billing /webhooks/billing', { state: 'drift', missing: ['invoice.paid'] }],
    ])
    await doctorCommand(
      {
        ...doctorFlagsOf(['--console', PUBLIC]),
        readWebhooks: () => Promise.resolve(states),
        now: () => NOW,
      },
      io,
      {},
    )
    const said = io.lines.join('\n')
    assert.match(said, /○ billing: webhook drift, missing invoice.paid/u)
    assert.match(
      said,
      /○ shop: webhook https:\/\/guard.example.com\/webhooks\/shop is registered by hand/u,
    )
    const json = keep(root)
    await doctorCommand({ ...doctorFlagsOf(['--json', '--fakes']), now: () => NOW }, json, {})
    const report = JSON.parse(json.lines.join('')) as {
      webhooks: { registrations: { by: string }[] }
    }
    assert.deepEqual(
      report.webhooks.registrations.map((one) => one.by),
      ['api', 'hand'],
    )
    assert.equal(readFileSync(join(root, '.env'), 'utf8'), '')
  } finally {
    drop()
  }
})

void test('AC-43: doctor asks a built guard each registered webhook state with the recipe and the key from .env', async () => {
  const { root, drop } = project('STRIPE_API_KEY=sk_test_planted\n')
  try {
    const plans = webhookPlans(root)
    const states = await guardWebhooks(root, { plans, publicAddress: PUBLIC }, () =>
      Promise.resolve(standIn(root, '{"state":"registered"}')),
    )
    assert.deepEqual(
      [...states.entries()],
      [['billing /webhooks/billing', { state: 'registered' }]],
    )
    const said = readFileSync(join(root, 'said'), 'utf8')
    assert.match(
      said,
      /^webhooks state --connections .* --connection billing --address https:\/\/guard.example.com\/webhooks\/billing --events charge.refunded,invoice.paid --recipe \{"server":"https:\/\/api.stripe.com"/u,
    )
    assert.match(said, /--secret-key STRIPE_WEBHOOK_SECRET\n/u)
    assert.match(said, /key-present/u)
    assert.doesNotMatch(said, /sk_test_planted/u)
    const failed = await guardWebhooks(root, { plans, publicAddress: PUBLIC }, () =>
      Promise.resolve(standIn(root, '', 1)),
    )
    assert.deepEqual(failed.get('billing /webhooks/billing'), {
      state: 'failed',
      reason: 'the guard refused',
    })
    const unbuilt = await guardWebhooks(root, { plans, publicAddress: PUBLIC }, () =>
      Promise.reject(new Error('no go toolchain')),
    )
    assert.equal(unbuilt.size, 0)
    const none = await guardWebhooks(root, { plans: [], publicAddress: PUBLIC })
    assert.equal(none.size, 0)
  } finally {
    drop()
  }
})

void test('AC-204: a webhook registered by API with no state prints one connect line, no paste-by-hand line', async () => {
  const { root, drop } = project()
  try {
    const said = (await doctor(root, ['--fakes'])).join('\n')
    assert.match(said, /baori connect billing --console <address> on live mode to register it/u)
    assert.doesNotMatch(said, /declares no registration/u)
    assert.doesNotMatch(said, /Paste in the vendor's webhook settings for billing/u)
    assert.match(said, /woocommerce: webhook .* by hand|registered by hand/u)
  } finally {
    drop()
  }
})
