import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import { expect } from 'playwright/test'
import type { Browser, Request } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { KEY_REFUSAL, startFakeGuard } from './fake-guard.js'
import { plan } from './page-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const GOOD = 'ops-key'

const carrying =
  (key: string) =>
  (request: Request): boolean =>
    request.url().endsWith('/api/agents') && request.headers().authorization === `Bearer ${key}`

void test('AC-22, AC-23: the key form submits on Enter, holds a second press while saving, and keeps a refused key', async () => {
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } })
  const guard = await startFakeGuard({ plan, mode: 'live', keys: [`Bearer ${GOOD}`] })
  try {
    page.setDefaultTimeout(10_000)
    await page.goto(guard.url)
    const form = page.getByRole('form', { name: 'Key for this guard' })
    await expect(form.getByRole('alert')).toHaveText(KEY_REFUSAL)
    const field = form.getByLabel('Key')
    const sent: Request[] = []
    page.on('request', (request) => {
      if (carrying('wrong-key')(request)) sent.push(request)
    })
    let release = (): void => undefined
    const held = new Promise<void>((done) => {
      release = done
    })
    await page.route('**/api/agents', async (route) => {
      if (carrying('wrong-key')(route.request())) await held
      await route.continue()
    })
    await field.fill('wrong-key')
    await field.press('Enter')
    const busy = form.getByRole('button', { name: 'Trying this key…' })
    await expect(busy).toBeDisabled()
    await field.press('Enter')
    release()
    await expect(form.getByRole('button', { name: 'Use this key' })).toBeEnabled()
    assert.equal(sent.length, 1)
    await expect(field).toHaveValue('wrong-key')
    await expect(form.getByRole('alert')).toHaveText(KEY_REFUSAL)
    await field.fill(GOOD)
    await field.press('Enter')
    await expect(form).toHaveCount(0)
  } finally {
    await page.close()
    await guard.close()
  }
})
