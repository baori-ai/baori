import type { Page } from 'playwright'

export const axeFindings = async (page: Page): Promise<unknown[]> =>
  page.evaluate(async () => {
    const axe = (globalThis as never as { axe: { run: () => Promise<{ violations: unknown[] }> } }).axe
    const result = await axe.run()
    return result.violations
  })
