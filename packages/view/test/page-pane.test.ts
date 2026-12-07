import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import type { Browser, Page } from 'playwright'

import { requireFreshBundle } from './bundle-support.js'
import { openShell } from './console-support.js'
import { asked, heldRow, pendingRow, pickRun, started } from './page-support.js'
import { openBrowser } from './walk-support.js'

let browser: Browser

before(async () => {
  requireFreshBundle()
  browser = await openBrowser()
})

after(async () => {
  await browser.close()
})

const guard = { runs: [heldRow], approvals: [pendingRow], events: [started(), asked(2)] }

interface Reads {
  readonly paths: Set<string>
  readonly keys: Set<string>
}

/** Every guard API read the page makes, by path with ids folded, and the key each one sent. */
const watchReads = (page: Page): Reads => {
  const reads: Reads = { paths: new Set(), keys: new Set() }
  page.on('request', (request) => {
    const { pathname } = new URL(request.url())
    if (!pathname.startsWith('/api/')) return
    reads.paths.add(`${request.method()} ${pathname.replace(/run_[\w-]+|apr_[\w-]+/g, ':id')}`)
    reads.keys.add(request.headers().authorization ?? 'none')
  })
  return reads
}

/** Waits until the page sends a read whose path ends with the given suffix. */
const readSent = (page: Page, suffix: string): Promise<unknown> =>
  page.waitForRequest((request) => new URL(request.url()).pathname.endsWith(suffix))

/** Waits until the chosen run's event stream opens, the last read a run choice makes. */
const streamOpened = (page: Page): Promise<unknown> => readSent(page, '/run_fake/events')

/** Waits for the next step test poll, sent once a second, which the watcher misses when it fires before the watch. */
const stepTestsPolled = (page: Page): Promise<unknown> => readSent(page, '/api/step-tests')

/** Waits for the next controls read, sent every five seconds, which the watcher misses when the first fires before the watch. */
const controlsPolled = (page: Page): Promise<unknown> => readSent(page, '/api/controls')

void test('AC-24: the pane page picks a run through the same guard reads and key, frames nothing, and offers no control action', async () => {
  const standalone = await openShell(browser, { guard })
  const full = watchReads(standalone.page)
  try {
    await Promise.all([
      streamOpened(standalone.page),
      stepTestsPolled(standalone.page),
      controlsPolled(standalone.page),
      pickRun(standalone.page, 'run_fake'),
    ])
    await standalone.page.locator('[data-step="largeRefund"]').waitFor()
  } finally {
    await standalone.done()
  }
  const pane = await openShell(browser, { path: '/console/pane', guard })
  const framed = watchReads(pane.page)
  try {
    const view = pane.page
    await Promise.all([
      streamOpened(pane.page),
      view
        .locator('[data-picker="yes"]')
        .getByLabel('Run', { exact: true })
        .selectOption('run_fake'),
    ])
    await view.locator('[data-step="largeRefund"]').waitFor()
    assert.equal(await view.locator('iframe').count(), 0)
    assert.ok(framed.paths.size > 0, 'the pane read nothing')
    for (const read of framed.paths) assert.ok(full.paths.has(read), `the pane alone reads ${read}`)
    assert.deepEqual([...framed.keys], [...full.keys])
    assert.equal(await view.locator('[data-control]').count(), 0)
    assert.equal(await view.getByRole('button', { name: 'Emergency stop' }).count(), 0)
  } finally {
    await pane.done()
  }
})
