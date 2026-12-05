import type { Browser, Locator, Page, Route } from 'playwright'

import { controlTable, type Controls } from '@baori/contract'

import { sidebarOf } from '../console-support.js'
import { startFakeGuard } from '../fake-guard.js'
import { plan, type Opened } from '../page-support.js'

/** A guard's controls API in the page: GET gives the state held here, a POST moves it or refuses it. */
export interface Held {
  answer: Controls | undefined
  posts: string[]
  refuse?: string
  hold?: Promise<void>
}

export const fulfil = async (route: Route, status: number, body: object): Promise<void> => {
  await route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) })
}

const serveControls = async (page: Page, held: Held): Promise<void> => {
  await page.route('**/api/controls**', async (route) => {
    const request = route.request()
    if (request.method() === 'GET') {
      if (held.answer === undefined) await fulfil(route, 503, { error: 'the store is down' })
      else await fulfil(route, 200, held.answer)
      return
    }
    const action = new URL(request.url()).pathname.replace('/api/controls/', '')
    held.posts.push(action)
    await held.hold
    if (held.refuse !== undefined) {
      await fulfil(route, 409, { error: held.refuse })
      return
    }
    const { reason } = (request.postDataJSON() ?? {}) as { reason?: string }
    const state = {
      action: (action.startsWith('un') ? 'none' : action) as Controls['state']['action'],
      revision: 1,
      who: 'ops',
      at: '2026-11-18T12:00:00Z',
      ...(reason === undefined ? {} : { reason }),
    }
    Object.assign(held, { answer: { state, table: controlTable } })
    await fulfil(route, 200, { state })
  })
}

export const openControls = async (
  browser: Browser,
  held: Held,
  board?: (route: Route) => Promise<void>,
): Promise<Opened> => {
  const page = await browser.newPage({ viewport: { width: 1440, height: 900 } })
  const guard = await startFakeGuard({ plan })
  page.setDefaultTimeout(10_000)
  await serveControls(page, held)
  if (board !== undefined) await page.route('**/api/brain/board', board)
  await page.goto(`${guard.url.replace(/\/$/, '')}/#controls`)
  return {
    page,
    guard,
    done: async () => {
      await page.close()
      await guard.close()
    },
  }
}

export const none = (): Controls => ({
  state: { action: 'none', revision: 0 },
  table: controlTable,
})

/** The sidebar footer's guard state. */
export const footer = (page: Page): Locator => sidebarOf(page).locator('[data-guard-state]')

export type OpenWith = (held: Held, board?: (route: Route) => Promise<void>) => Promise<Opened>
