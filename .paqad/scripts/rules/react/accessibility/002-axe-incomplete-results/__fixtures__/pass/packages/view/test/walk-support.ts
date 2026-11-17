import type { Page } from 'playwright'

export const axeFindings = async (page: Page): Promise<string[]> =>
  page.evaluate(async () => {
    const axe = (globalThis as never as { axe: { run: () => Promise<{ violations: { id: string }[]; incomplete: { id: string }[] }> } }).axe
    const { violations, incomplete } = await axe.run()
    return [...violations, ...incomplete].map((r) => r.id)
  })
