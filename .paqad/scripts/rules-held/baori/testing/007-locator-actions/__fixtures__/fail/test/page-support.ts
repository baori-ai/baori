import type { Page } from 'playwright'

export async function confirm(otherPage: Page): Promise<void> {
  await otherPage.hover('.confirm')
  await otherPage.press('.confirm', 'Enter')
}
