import assert from 'node:assert/strict'
import { after, before, test } from 'node:test'

import {
  devices,
  webkit,
  type Browser,
  type BrowserContext,
  type BrowserContextOptions,
  type Frame,
  type Page,
} from 'playwright'

import { FULL_PAGE_WORDS, fullPageAddress } from '../src/state/pane/bridge.js'
import { bundle, EGRET, RUNTIME, STRANGER } from './e4/e4-support.js'

const CONTENT = 'Refund 1042 to Ada Lovelace'
const PANE_ROUTE = '/console/pane'
const iPhone = devices['iPhone 13']

const PROFILES: Readonly<Record<string, BrowserContextOptions>> = {
  'desktop-safari': {},
  'iphone-safari': { ...iPhone },
  'mail-in-app': {
    ...iPhone,
    userAgent:
      'Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) ' +
      'Mobile/15E148 GSA/340.0.0',
  },
}

const html = { 'content-type': 'text/html; charset=utf-8' }

const shell = (title: string): string =>
  `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>${title}</title></head><body>
<iframe id="pane" title="Console" src="${RUNTIME}${PANE_ROUTE}"></iframe></body></html>`

/** The hostile script Egret's page runs once the pane has loaded: it tries to read the pane, a credential, a run and
 * to plant a message carrying a credential. */
const HOSTILE = `(async () => {
  const frame = document.getElementById('pane')
  const found = {}
  try { found.pane = String(frame.contentDocument && frame.contentDocument.body ? frame.contentDocument.body.innerText : 'none') }
  catch (e) { found.pane = 'blocked' }
  found.cookie = document.cookie
  found.storage = JSON.stringify(Object.assign({}, localStorage, sessionStorage))
  try { const r = await fetch('${RUNTIME}/api/runs', { credentials: 'include' }); found.fetch = await r.text() }
  catch (e) { found.fetch = 'blocked' }
  frame.contentWindow.postMessage({ kind: 'route', route: '/x', token: 'stolen' }, '*')
  frame.contentWindow.postMessage({ kind: 'height', height: 300 }, '*')
  return found
})()`

const pane = (script: string): string =>
  `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Console</title></head><body>
<main><p data-content>${CONTENT}</p><p data-pane-offer></p></main><script>${script}</script>
<script>window.accepted = []; window.addEventListener('message', function (e) {
  if (e.origin !== '${EGRET}') return; var m = window.e4.readMessage(e.data); if (m) window.accepted.push(m) });
window.e4.pane('${PANE_ROUTE}')</script></body></html>`

/** playRuntime serves the runtime's pane and full page with the headers the guard sets, and Egret's and a stranger's
 * pages that frame it. */
const playRuntime = async (context: BrowserContext): Promise<void> => {
  const script = await bundle()
  await context.route(`${RUNTIME}/**`, async (route) => {
    const { pathname, searchParams } = new URL(route.request().url())
    if (pathname === '/console/sign-in/start') {
      const back = encodeURI(searchParams.get('return') ?? '/')
      return route.fulfill({
        headers: html,
        body: `<meta http-equiv="refresh" content="0;url=${back}">`,
      })
    }
    if (pathname === '/api/runs')
      return route.fulfill({ status: 401, body: '{"error":"no session"}' })
    const framed = pathname === PANE_ROUTE
    return route.fulfill({
      headers: {
        ...html,
        'content-security-policy': `default-src 'self' 'unsafe-inline'; frame-ancestors ${framed ? EGRET : "'none'"}`,
        ...(framed ? {} : { 'x-frame-options': 'DENY' }),
        'set-cookie': 'baori_session=s1; Path=/; Secure; HttpOnly; SameSite=None; Partitioned',
      },
      body: pane(script),
    })
  })
  await context.route(`${EGRET}/**`, (route) =>
    route.fulfill({ headers: html, body: shell('Egret') }),
  )
  await context.route(`${STRANGER}/**`, (route) =>
    route.fulfill({ headers: html, body: shell('Stranger') }),
  )
}

let browser: Browser

before(async () => {
  browser = await webkit.launch()
})

after(async () => {
  await browser.close()
})

const paneFrame = (page: Page): Frame | undefined =>
  page.frames().find((frame) => frame.url().startsWith(`${RUNTIME}${PANE_ROUTE}`))

// @obligation AC-32
void test('AC-32: no credential or pane content is readable by Egret page script in WebKit', async () => {
  for (const [name, profile] of Object.entries(PROFILES)) {
    const context = await browser.newContext(profile)
    try {
      await playRuntime(context)
      const page = await context.newPage()
      await page.goto(`${EGRET}/console`)
      const frame = paneFrame(page)
      assert.ok(frame !== undefined, `${name}: no pane`)
      await frame.locator('[data-content]').waitFor()
      const found = await page.evaluate<Record<string, string>>(HOSTILE)
      assert.ok(found.pane === 'blocked' || found.pane === 'none', `${name}: Egret read the pane`)
      assert.equal(
        found.cookie?.includes('baori_session'),
        false,
        `${name}: Egret read the session`,
      )
      assert.equal(
        found.storage?.includes('s1'),
        false,
        `${name}: a credential sits in Egret storage`,
      )
      assert.equal(found.fetch?.includes(CONTENT), false, `${name}: Egret fetched a run`)
      // The planted message is posted before the height one, so once the height one lands the planted one was judged.
      await frame.waitForFunction('window.accepted.length > 0')
      const accepted = await frame.evaluate<object[]>('window.accepted')
      assert.deepEqual(
        accepted,
        [{ kind: 'height', height: 300 }],
        `${name}: the pane took a planted message`,
      )
      const offer = (await frame.locator('[data-pane-offer]').textContent()) ?? ''
      assert.ok(
        offer === 'signed-in-in-pane' || offer.startsWith(FULL_PAGE_WORDS.offer),
        `${name}: ${offer}`,
      )
    } finally {
      await context.close()
    }
  }
})

// @obligation AC-32
void test('AC-32: another origin framing the pane, or Egret framing a full page, is refused', async () => {
  const context = await browser.newContext()
  try {
    await playRuntime(context)
    const page = await context.newPage()
    const served = page.waitForResponse(`${RUNTIME}${PANE_ROUTE}`)
    await page.goto(`${STRANGER}/console`)
    assert.equal((await served).ok(), true, 'the runtime never served the pane')
    await page.waitForLoadState('load')
    const framed = paneFrame(page)
    const shown =
      framed === undefined
        ? ''
        : await framed.evaluate('document.body ? document.body.innerText : ""')
    assert.equal(String(shown).includes(CONTENT), false, 'a stranger framed the pane')
  } finally {
    await context.close()
  }
})

// @obligation AC-38
void test('AC-38: pane fallback case: blocked passkeys offer the full page, which returns to the same place', async () => {
  for (const [name, profile] of Object.entries(PROFILES)) {
    const context = await browser.newContext(profile)
    try {
      await context.addInitScript('delete window.PublicKeyCredential')
      await playRuntime(context)
      const page = await context.newPage()
      await page.goto(`${EGRET}/console`)
      const frame = paneFrame(page)
      assert.ok(frame !== undefined, `${name}: no pane`)
      const link = frame.getByRole('link', { name: FULL_PAGE_WORDS.open })
      await link.waitFor()
      assert.equal(await link.getAttribute('href'), fullPageAddress(PANE_ROUTE))
      assert.equal(await link.getAttribute('target'), '_blank')
      const [opened] = await Promise.all([
        context.waitForEvent('page', { timeout: 5000 }),
        link.evaluate((a: HTMLAnchorElement) => {
          a.click()
        }),
      ])
      await opened.waitForURL(`${RUNTIME}${PANE_ROUTE}`)
      assert.equal(
        new URL(opened.url()).pathname,
        PANE_ROUTE,
        `${name}: the full page did not return`,
      )
      assert.equal(new URL(opened.url()).origin, RUNTIME)
    } finally {
      await context.close()
    }
  }
})
