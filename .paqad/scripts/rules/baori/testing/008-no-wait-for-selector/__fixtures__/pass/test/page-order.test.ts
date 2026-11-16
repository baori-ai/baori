import { test } from 'node:test'
import { expect, type Page } from '@playwright/test'

test('shows the receipt', async () => {
  const page = await open() as Page
  await expect(page.locator('.receipt')).toBeVisible()
  await page.locator('.total').waitFor()
})
