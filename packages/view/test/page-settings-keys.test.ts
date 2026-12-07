import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { checked, group, openShell } from './console-support.js'
import { axeViolations, openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

for (const theme of ['light', 'dark'] as const) {
  void test(`AC-24 FR-18 FR-19: Settings passes axe with ${theme} pinned, and each choice is a keyboard radio group`, async () => {
    const { page, done } = await openShell(browser, {
      hash: '#settings',
      stored: { 'baori.view.theme': theme, 'baori.view.motion': 'reduced' },
    })
    try {
      await page.getByRole('heading', { level: 1, name: 'Settings' }).waitFor()
      await page.evaluate(() => document.fonts.ready.then(() => undefined))
      assert.deepEqual(await axeViolations(page), [])
      for (const name of ['Appearance', 'Movement', 'Speed', 'Words']) {
        assert.equal(await group(page, name).count(), 1, name)
        assert.equal(await group(page, name).locator('[tabindex="0"]').count(), 1, name)
      }
      const movement = group(page, 'Movement')
      await movement.locator('[aria-checked="true"]').focus()
      await page.keyboard.press('ArrowRight')
      assert.equal(await checked(page, 'Movement'), 'system')
      assert.equal(
        await page.evaluate(() => document.activeElement?.getAttribute('data-value')),
        'system',
      )
      await page.keyboard.press('ArrowLeft')
      assert.equal(await checked(page, 'Movement'), 'reduced')
      await page.keyboard.press('Tab')
      assert.notEqual(
        await page.evaluate(() =>
          document.activeElement?.closest('[role="radiogroup"]')?.getAttribute('data-choice'),
        ),
        'movement',
      )
      const outline = await movement.locator('[aria-checked="true"]').evaluate((node) => {
        ;(node as HTMLElement).focus()
        return getComputedStyle(node).outlineStyle
      })
      assert.equal(outline, 'solid')
      assert.equal(
        await page
          .getByRole('region', { name: 'Motion' })
          .getByRole('switch', { name: 'Bao’s personality' })
          .getAttribute('aria-checked'),
        'true',
      )
    } finally {
      await done()
    }
  })
}
