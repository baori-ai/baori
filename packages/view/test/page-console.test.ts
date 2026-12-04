import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { openShell, sidebarOf, titleFocused, viewPolicy } from './console-support.js'
import { recorded } from './events-support.js'
import { heldRow, runOption } from './page-support.js'
import { axeViolations, openBrowser, outlineOfFocused } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const DIAGRAM = 'The living diagram of this agent'

void test('AC-10 FR-12 FR-15: Settings in the sidebar sets #settings, and Back brings the Living view back without a reload', async () => {
  const { page, done } = await openShell(browser)
  try {
    await page.getByRole('group', { name: DIAGRAM }).waitFor()
    await page.evaluate(() => {
      ;(globalThis as unknown as { baoriSame: boolean }).baoriSame = true
    })
    const nav = page.getByRole('navigation', { name: 'Pages' })
    assert.equal(
      await nav.getByRole('link', { name: 'Living view' }).getAttribute('aria-current'),
      'page',
    )
    await nav.getByRole('link', { name: 'Settings' }).click()
    await page.getByRole('heading', { level: 1, name: 'Settings' }).waitFor()
    assert.equal(new URL(page.url()).hash, '#settings')
    assert.equal(await page.title(), 'Settings · Baori')
    assert.equal(await titleFocused(page), 'settings')
    assert.equal(
      await nav.getByRole('link', { name: 'Settings' }).getAttribute('aria-current'),
      'page',
    )
    await page.goBack()
    await page.getByRole('group', { name: DIAGRAM }).waitFor()
    assert.equal(await page.title(), 'Living view · Baori')
    assert.equal(await titleFocused(page), 'living-view')
    assert.equal(
      await page.evaluate(() => (globalThis as unknown as { baoriSame?: boolean }).baoriSame),
      true,
    )
  } finally {
    await done()
  }
})

void test('AC-11: a link ending in #settings opens Settings first, marked as the current page', async () => {
  const { page, done } = await openShell(browser, { hash: '#settings' })
  try {
    await page.getByRole('heading', { level: 1, name: 'Settings' }).waitFor()
    const link = sidebarOf(page).getByRole('link', { name: 'Settings' })
    assert.equal(await link.getAttribute('aria-current'), 'page')
    assert.equal(await page.locator('[data-page="living-view"]').isHidden(), true)
  } finally {
    await done()
  }
})

for (const hash of ['', '#run-history-zq7', '#needs-you', '#setings', '#%3Cimg%20src%3Dx%3E']) {
  void test(`AC-12 AC-13 AC-14: the hash "${hash}" opens the Living view, never shows the hash, and Back still works`, async () => {
    const { page, guard, done } = await openShell(browser, { hash })
    try {
      await page.getByRole('group', { name: DIAGRAM }).waitFor()
      const text = (await page.locator('body').textContent()) ?? ''
      if (hash !== '') assert.equal(text.includes(decodeURIComponent(hash.slice(1))), false)
      assert.equal(await page.locator('img').count(), 0)
      await page.goto(`${guard.url}#settings`)
      await page.getByRole('heading', { level: 1, name: 'Settings' }).waitFor()
      await page.goBack()
      await page.getByRole('group', { name: DIAGRAM }).waitFor()
    } finally {
      await done()
    }
  })
}

void test('AC-15 AC-16: a ?run= link opens that run inside the shell, and the rail, search and Technical switch work as before', async () => {
  const { page, done } = await openShell(browser, {
    path: '/?run=run_fake',
    guard: { runs: [heldRow], events: recorded('events-untrusted.jsonl') },
  })
  try {
    await page.getByRole('group', { name: DIAGRAM }).waitFor()
    await page.waitForFunction(
      () =>
        document.querySelector<HTMLSelectElement>(
          '[data-picker="yes"] select:has(option[data-run])',
        )?.value === 'run_fake',
    )
    assert.ok((await page.locator('[data-picker="yes"]').count()) === 1)
    const technical = page.locator('[data-switch="technical"]')
    const was = await technical.getAttribute('aria-pressed')
    await technical.click()
    assert.notEqual(await technical.getAttribute('aria-pressed'), was)
  } finally {
    await done()
  }
})

void test('AC-22 AC-23 INV-5: the sidebar shows only on the standalone view, never on the pane page or in its frame, where the title bar picker and the Baori name show instead', async () => {
  const standalone = await openShell(browser)
  try {
    await sidebarOf(standalone.page).waitFor()
    assert.equal(await sidebarOf(standalone.page).count(), 1)
    assert.equal(await standalone.page.locator('[data-lockup]').count(), 1)
    assert.equal(await standalone.page.locator('[data-brand]').count(), 0)
  } finally {
    await standalone.done()
  }
  const pane = await openShell(browser, { path: '/console/pane', hash: '#settings' })
  try {
    await pane.page.locator('[data-pane]').waitFor()
    assert.equal(await sidebarOf(pane.page).count(), 0)
    const frame = pane.page.frameLocator('[data-pane]')
    await frame.getByRole('group', { name: DIAGRAM }).waitFor()
    assert.equal(await frame.locator('[data-sidebar]').count(), 0)
    assert.equal(
      await frame.locator('[data-picker="yes"]').locator('[data-brand]').textContent(),
      'Baori',
    )
    await frame.locator('[data-picker="yes"]').getByLabel('Run', { exact: true }).waitFor()
    await frame.locator('[data-picker="yes"]').getByLabel('Agent', { exact: true }).waitFor()
    assert.equal(await frame.getByRole('heading', { name: 'Settings' }).count(), 0)
  } finally {
    await pane.done()
  }
})

void test('AC-25: the Living view has no agent list, run list, run filters, learned list or board, and renders when the learned read fails', async () => {
  const { page, done } = await openShell(browser, {
    guard: { failing: ['/api/learning/learned'], runs: [heldRow] },
  })
  try {
    await runOption(page, 'run_fake').waitFor({ state: 'attached' })
    await page.getByRole('group', { name: DIAGRAM }).waitFor()
    assert.equal(
      await page.getByRole('region', { name: 'See: the picture of the business' }).count(),
      0,
    )
    assert.equal(await page.getByRole('navigation', { name: 'Agents and runs' }).count(), 0)
    assert.equal(await page.locator('[data-quiet]').count(), 0)
    assert.equal(await page.getByRole('searchbox').count(), 0)
    assert.equal(await page.getByRole('alert').count(), 0)
    assert.equal(await page.locator('[data-picker="yes"]').count(), 1)
  } finally {
    await done()
  }
})

void test('AC-27 FR-26: at 320 px the sidebar is a top row with the lockup, the destinations and the theme switch, and the page never scrolls sideways', async () => {
  const { page, done } = await openShell(browser, { width: 320 })
  try {
    const side = sidebarOf(page)
    await side.waitFor()
    for (const part of [
      '[data-lockup]',
      '[data-destination="settings"]',
      '[data-choice="sidebar-theme"]',
    ]) {
      assert.equal(await side.locator(part).isVisible(), true, part)
    }
    assert.equal(await side.locator('[data-workspace]').isVisible(), false)
    const box = await side.boundingBox()
    assert.ok(box !== null && box.width <= 320 && box.y === 0)
    assert.equal(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
      ),
      true,
    )
    assert.equal(await page.getByRole('button', { name: /menu/i }).count(), 0)
  } finally {
    await done()
  }
})

void test('AC-31 FR-7 FR-32: under the guard’s unchanged page policy the pre-paint file loads from /assets/ and nothing is refused', async () => {
  const policy = viewPolicy()
  assert.match(policy, /^default-src 'self';/)
  const { page, done } = await openShell(browser, {
    guard: { policy },
    stored: { 'baori.view.theme': 'dark' },
  })
  const refused: string[] = []
  page.on('console', (message) => {
    if (/Content Security Policy|Refused/i.test(message.text())) refused.push(message.text())
  })
  try {
    await page.getByRole('group', { name: DIAGRAM }).waitFor()
    const scripts = await page.evaluate(() =>
      [...document.querySelectorAll('script')].map((one) => ({
        src: one.getAttribute('src'),
        inline: one.textContent.trim().length > 0,
      })),
    )
    assert.match(scripts[0]?.src ?? '', /^\/assets\/look-early-[0-9a-f]{8}\.js$/)
    assert.ok(scripts.every(({ src, inline }) => src !== null && !inline))
    assert.equal(await page.locator('html').getAttribute('data-theme'), 'dark')
    await page.reload()
    await page.getByRole('group', { name: DIAGRAM }).waitFor()
    assert.deepEqual(refused, [])
  } finally {
    await done()
  }
})

void test('AC-35: on fakes the workspace card reads Local · fakes and names no project', async () => {
  const { page, done } = await openShell(browser)
  try {
    const card = page.locator('[data-workspace]')
    await page.getByRole('group', { name: DIAGRAM }).waitFor()
    assert.equal(await card.textContent(), 'Local · fakes')
    assert.match(
      (await page.locator('[data-runtime]').textContent()) ?? '',
      /Local runtime · fakes/,
    )
  } finally {
    await done()
  }
  const live = await openShell(browser, { guard: { mode: 'live' } })
  try {
    await live.page.getByRole('group', { name: DIAGRAM }).waitFor()
    assert.equal(await live.page.locator('[data-workspace]').textContent(), 'Local · live')
  } finally {
    await live.done()
  }
})

for (const colorScheme of ['light', 'dark'] as const) {
  void test(`AC-24 AC-36: the shell passes axe with the ${colorScheme} theme pinned`, async () => {
    const { page, done } = await openShell(browser, {
      stored: { 'baori.view.theme': colorScheme, 'baori.view.motion': 'reduced' },
      colorScheme: colorScheme === 'light' ? 'dark' : 'light',
    })
    try {
      await page.getByRole('group', { name: DIAGRAM }).waitFor()
      await page.evaluate(() => document.fonts.ready.then(() => undefined))
      assert.equal(await page.locator('html').getAttribute('data-theme'), colorScheme)
      assert.deepEqual(await axeViolations(page), [])
    } finally {
      await done()
    }
  })
}

void test('AC-10 FR-12: a page change focuses the title with no ring, while a Tab still rings the link it reaches', async () => {
  const { page, done } = await openShell(browser)
  try {
    const nav = page.getByRole('navigation', { name: 'Pages' })
    await nav.getByRole('link', { name: 'Settings' }).focus()
    await page.keyboard.press('Enter')
    await page.getByRole('heading', { level: 1, name: 'Settings' }).waitFor()
    assert.equal(await titleFocused(page), 'settings')
    assert.equal(await outlineOfFocused(page), 'none')
    await page.keyboard.press('Shift+Tab')
    assert.equal(await outlineOfFocused(page), 'solid')
  } finally {
    await done()
  }
})

void test('AC-1: the destinations sit in compact rows and every select wears the kit input look', async () => {
  const { page, done } = await openShell(browser, { hash: '#runs' })
  try {
    const nav = page.getByRole('navigation', { name: 'Pages' })
    const one = await nav.getByRole('link', { name: 'Living view' }).boundingBox()
    const two = await nav.getByRole('link', { name: /^Needs you/ }).boundingBox()
    assert.ok(one !== null && two !== null)
    assert.ok(two.y - one.y <= 44, `rows sit ${String(two.y - one.y)} px apart`)
    const looks = await page.evaluate(() =>
      [...document.querySelectorAll('select')].map((each) => getComputedStyle(each).appearance),
    )
    assert.ok(looks.length > 0)
    assert.deepEqual(new Set(looks), new Set(['none']))
  } finally {
    await done()
  }
})
