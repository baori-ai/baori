import { chromium, type Page } from 'playwright'

export async function ready(page: Page): Promise<void> {
  await page.waitForSelector('[data-ready]', { state: 'attached' })
}
