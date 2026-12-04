import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import { expect } from 'playwright/test'
import type { Browser, Locator } from 'playwright'

import { controlTable } from '@baori/contract'

import { requireFreshBundle } from './bundle-support.js'
import { footer, none, openControls, type Held, type OpenWith } from './support/controls-support.js'
import { axeViolations, openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const openWith: OpenWith = (held, board) => openControls(browser, held, board)

void test('AC-38: the banner names the state in force, and says unknown when the read fails', async () => {
  const held: Held = {
    answer: {
      state: {
        action: 'pause',
        revision: 1,
        who: 'ops',
        at: '2026-11-18T12:00:00Z',
        reason: '<b>a deploy</b>',
      },
      table: controlTable,
    },
    posts: [],
  }
  const { page, done } = await openWith(held)
  try {
    const controls = page.locator('[data-control-state]')
    await expect(controls).toContainText(
      'Pause is in force, applied by ops at 2026-11-18T12:00:00Z.',
    )
    await expect(controls).toContainText('Reason: <b>a deploy</b>')
    await expect(controls).toContainText('New runs: Queued for later')
    await expect(controls.locator('b')).toHaveCount(0)
    held.answer = undefined
    await page.reload()
    await expect(controls).toContainText('The control state is unknown')
    await expect(page.locator('[data-control]')).toHaveCount(0)
  } finally {
    await done()
  }
})

void test('AC-39: Stop asks to confirm with its row, disables the buttons while it applies, and shows a refusal', async () => {
  let release = (): void => undefined
  const held: Held = { answer: none(), posts: [], hold: new Promise((done) => (release = done)) }
  const { page, done } = await openWith(held)
  try {
    await expect(page.locator('[data-control]')).toHaveCount(3)
    await page.locator('[data-control="stop"]').click()
    const confirm = page.locator('[data-control-confirm="stop"]')
    await expect(confirm).toContainText('Parked runs: Cancelled, with a reason')
    await expect(confirm).toContainText('Tickets that arrive: Refused')
    assert.deepEqual(held.posts, [])
    await page.locator('[data-control-apply="stop"]').click()
    await expect(page.locator('[data-control="pause"]')).toBeDisabled()
    await expect(page.locator('[data-control="stop"]')).toHaveText('Applying')
    release()
    await expect(page.locator('[data-controls-page="stop"]')).toBeVisible()
    await expect(page.locator('[data-control="pause"]')).toHaveCount(0)
    await expect(page.locator('[data-control="undoStop"]')).toBeVisible()
    held.refuse = 'Stop is in force, applied by ops, so Stop cannot be applied.'
    await page.locator('[data-control="emergencyStop"]').click()
    await page.locator('[data-control-apply="emergencyStop"]').click()
    await expect(page.getByRole('alert').filter({ hasText: held.refuse })).toBeVisible()
    assert.deepEqual(held.posts, ['stop', 'emergencyStop'])
  } finally {
    await done()
  }
})

void test('AC-40: by keyboard alone focus moves into the confirmation and back, never onto Emergency stop', async () => {
  const held: Held = {
    answer: { ...none(), heldRuns: [{ id: 'run_held', agent: 'refund', status: 'held' }] },
    posts: [],
  }
  const { page, done } = await openWith(held)
  try {
    const opener = page.locator('[data-control="emergencyStop"]')
    await opener.focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('button', { name: 'Cancel', exact: true })).toBeFocused()
    await expect(page.locator('[data-control-apply="emergencyStop"]')).not.toBeFocused()
    await page.keyboard.press('Escape')
    await expect(opener).toBeFocused()
    const release = page.locator('[data-control="release"]')
    await release.focus()
    await page.keyboard.press('Enter')
    await expect(page.getByRole('heading', { name: 'Held runs' })).toBeFocused()
    await expect(page.locator('[data-held-run="run_held"]')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(release).toBeFocused()
    assert.deepEqual(held.posts, [])
  } finally {
    await done()
  }
})

void test('AC-2 AC-28 AC-73 AC-82: #controls opens Controls first with its title, sentence, normal state and one action', async () => {
  const { page, done } = await openWith({ answer: none(), posts: [] })
  try {
    await page.getByRole('heading', { level: 1, name: 'Controls' }).waitFor()
    await page.getByText('One place to pause or stop every agent').waitFor()
    const card = page.getByRole('region', { name: 'What is in force' })
    await expect(
      card.getByRole('heading', { name: 'Everything is running normally' }),
    ).toBeVisible()
    await expect(card.getByRole('button')).toHaveCount(0)
    await page.getByRole('region', { name: 'Stuck or unhandled' }).waitFor()
    assert.equal(await page.getByRole('region', { name: 'Access key' }).count(), 1)
    assert.deepEqual(await axeViolations(page), [])
  } finally {
    await done()
  }
})

void test('AC-29: each card lists what happens to new runs, running work and waiting runs, Pause applies at once', async () => {
  const held: Held = { answer: none(), posts: [] }
  const { page, done } = await openWith(held)
  try {
    const pause = page.getByRole('region', { name: 'Pause', exact: true })
    await expect(pause).toContainText('New runs')
    await expect(pause).toContainText('Running work')
    await expect(pause).toContainText('Parked runs')
    const stop = page.getByRole('region', { name: 'Stop', exact: true })
    await expect(stop).toContainText('Refused')
    await pause.getByRole('button', { name: 'Pause' }).click()
    await expect(footer(page)).toHaveText('Paused')
    assert.deepEqual(held.posts, ['pause'])
    const card = page.getByRole('region', { name: 'What is in force' })
    await card.getByRole('button', { name: 'Unpause' }).click()
    await expect(footer(page)).toHaveText('All agents running')
    assert.deepEqual(held.posts, ['pause', 'unpause'])
  } finally {
    await done()
  }
})

const paintOf = (target: Locator): Promise<readonly string[]> =>
  target.evaluate((element) => {
    const { backgroundColor, borderTopStyle, borderTopWidth } = getComputedStyle(element)
    return [backgroundColor, borderTopStyle, borderTopWidth]
  })

void test('AC-29 AC-33: Emergency stop is the one filled danger button and Use this key is a bordered button', async () => {
  const held: Held = { answer: none(), posts: [] }
  const { page, done } = await openWith(held)
  try {
    const [danger] = await paintOf(page.locator('[data-control="emergencyStop"]'))
    const [calm] = await paintOf(page.locator('[data-control="stop"]'))
    assert.notEqual(danger, 'rgba(0, 0, 0, 0)')
    assert.notEqual(danger, calm)
    const [, style, width] = await paintOf(page.getByRole('button', { name: 'Use this key' }))
    assert.equal(style, 'solid')
    assert.notEqual(width, '0px')
  } finally {
    await done()
  }
})

void test('AC-30: the ask-first dialog starts on Cancel, keeps Tab inside, closes on Esc and gives focus back to Stop', async () => {
  const { page, done } = await openWith({ answer: none(), posts: [] })
  try {
    const stop = page.locator('[data-control="stop"]')
    await stop.click()
    const dialog = page.getByRole('dialog', { name: 'Apply Stop?' })
    await expect(dialog.getByRole('button', { name: 'Cancel' })).toBeFocused()
    for (let press = 0; press < 5; press += 1) {
      await page.keyboard.press('Tab')
      assert.equal(await dialog.evaluate((node) => node.contains(document.activeElement)), true)
    }
    await page.keyboard.press('Shift+Tab')
    assert.equal(await dialog.evaluate((node) => node.contains(document.activeElement)), true)
    await page.keyboard.press('Escape')
    await expect(dialog).toHaveCount(0)
    await expect(stop).toBeFocused()
  } finally {
    await done()
  }
})

void test('AC-31: Cancel sends nothing and keeps the footer; confirming shows Stopped, who, when, reason and undo', async () => {
  const held: Held = { answer: none(), posts: [] }
  const { page, done } = await openWith(held)
  try {
    await page.locator('[data-control="stop"]').click()
    await page.getByRole('dialog').getByRole('button', { name: 'Cancel' }).click()
    assert.deepEqual(held.posts, [])
    await expect(footer(page)).toHaveText('All agents running')
    await page.locator('[data-control="stop"]').click()
    await page.getByLabel('Reason (optional)').fill('a leak')
    await page.locator('[data-control-apply="stop"]').click()
    await expect(footer(page)).toHaveText('Stopped')
    const card = page.getByRole('region', { name: 'What is in force' })
    await expect(card).toContainText('Stop is in force, applied by ops at 2026-11-18T12:00:00Z.')
    await expect(card).toContainText('Reason: a leak')
    await expect(card.getByRole('button', { name: 'Undo stop' })).toBeVisible()
    assert.deepEqual(held.posts, ['stop'])
  } finally {
    await done()
  }
})
