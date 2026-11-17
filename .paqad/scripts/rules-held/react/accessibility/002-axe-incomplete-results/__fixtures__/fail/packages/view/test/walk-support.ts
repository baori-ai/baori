import type { Page } from 'playwright'

export const axeFindings = async (page: Page): Promise<string[]> =>
  page.evaluate(async () => {
    const axe = (globalThis as never as { axe: { run: () => Promise<{ violations: { id: string }[] }> } }).axe
    // the incomplete results are ignored here
    const found = await axe.run()
    return found.violations.map((r) => r.id)
  })
