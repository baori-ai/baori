import type { Page } from 'playwright'

export const captionOf = async (page: Page): Promise<string> =>
  (await page.textContent('[data-caption]')) ?? ''

export const statusOf = (page: Page, path: string): Promise<string | null> =>
  page.locator(`[data-step="${path}"]`).getAttribute('data-status')

export const captionIs = async (page: Page, text: string): Promise<void> => {
  await page.waitForFunction(
    (want) => document.querySelector('[data-caption]')?.textContent === want,
    text,
  )
}

export const statusIs = async (page: Page, path: string, status: string): Promise<void> => {
  await page.waitForSelector(`[data-step="${path}"][data-status="${status}"]`)
}

export const settled = async (page: Page): Promise<void> => {
  for (let round = 0; round < 3; round += 1) {
    await page.evaluate(
      () =>
        new Promise((done) => {
          const channel = new MessageChannel()
          channel.port1.onmessage = () => {
            done(null)
          }
          channel.port2.postMessage(null)
        }),
    )
  }
}
