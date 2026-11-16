import type { Page } from 'playwright'

export async function count(page: Page): Promise<number> {
  return page.$$eval('li', (items) => items.length)
}
