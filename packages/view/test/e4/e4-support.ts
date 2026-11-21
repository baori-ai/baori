import { join } from 'node:path'

import { build } from 'esbuild'
import type { BrowserContext, Page } from 'playwright'

import type { BoundAction } from '../../src/state/stepup/stepup.js'

export const RUNTIME = 'https://runtime.test'
export const EGRET = 'https://app.egret.test'
export const STRANGER = 'https://stranger.test'
export const CHALLENGE = 'ab'.repeat(24)
const SECRET: BoundAction = { kind: 'secret', target: 'STRIPE_KEY' }

let bundled: string | undefined

/** The step-up prompt, the pane bridge and the page wiring, bundled for the browser once. */
export const bundle = async (): Promise<string> => {
  if (bundled !== undefined) return bundled
  const out = await build({
    entryPoints: [join(import.meta.dirname, 'e4-entry.ts')],
    bundle: true,
    write: false,
    format: 'iife',
    target: 'es2022',
  })
  bundled = out.outputFiles[0]?.text ?? ''
  return bundled
}

const STYLE = `body{font:16px system-ui;margin:24px;color:#1b1b1f;background:#fff}
[role=dialog],[role=alertdialog]{border:2px solid #1b1b1f;border-radius:8px;padding:16px;max-width:420px;margin-top:16px}
button{font:inherit;margin:8px 8px 0 0;padding:8px 12px}button:focus-visible,a:focus-visible{outline:3px solid #0b57d0;outline-offset:2px}
[data-step-up-action]{display:block;font-size:18px;margin:8px 0}`

/** guardedHTML is a console page with one guarded action: save a secret value. */
export const guardedHTML = (script: string, action: BoundAction = SECRET): string =>
  `<!doctype html><html lang="en"><head><meta charset="utf-8"><title>Secrets</title><style>${STYLE}</style></head>
<body><main><h1>Secrets</h1><label>Secret value <input data-secret value="sk_live_typed"></label>
<button type="button" data-save>Save STRIPE_KEY</button><p data-page-status role="status"></p></main>
<script>${script}</script><script>window.e4.guardedPage(${JSON.stringify(action)})</script></body></html>`

const html = { 'content-type': 'text/html; charset=utf-8' }

/** guardRuntime plays the runtime's secrets route: the first call asks for a step-up, the retry naming the challenge
 * is taken once. */
export const guardRuntime = async (context: BrowserContext, page: string): Promise<string[]> => {
  const calls: string[] = []
  let used = false
  await context.route(`${RUNTIME}/**`, async (route) => {
    const request = route.request()
    const { pathname } = new URL(request.url())
    if (pathname !== '/api/secrets/STRIPE_KEY') return route.fulfill({ headers: html, body: page })
    const header = request.headers()['baori-step-up'] ?? ''
    calls.push(header === '' ? 'asked' : 'retried')
    if (header === CHALLENGE && !used) {
      used = true
      return route.fulfill({ status: 204 })
    }
    const status = header === '' ? 401 : 410
    return route.fulfill({
      status,
      contentType: 'application/json',
      body: JSON.stringify({
        code: header === '' ? 'step_up_required' : 'challenge_used',
        challenge: {
          id: CHALLENGE,
          url: `/console/step-up?challenge=${CHALLENGE}`,
          expiresAt: '2026-11-21T12:05:00Z',
        },
      }),
    })
  })
  return calls
}

/** openGuarded opens the guarded page in a context, with the runtime played. */
export const openGuarded = async (
  context: BrowserContext,
  action?: BoundAction,
): Promise<{ page: Page; calls: string[] }> => {
  const calls = await guardRuntime(context, guardedHTML(await bundle(), action))
  const page = await context.newPage()
  await page.goto(`${RUNTIME}/console/secrets`)
  return { page, calls }
}
