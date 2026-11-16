import type { Page } from 'playwright'

const TAGS = ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa', 'best-practice']

export const axeFindings = async (page: Page): Promise<unknown[]> =>
  page.evaluate(async (tags) => {
    const axe = (globalThis as never as { axe: { run: (o: object) => Promise<{ violations: unknown[] }> } }).axe
    const result = await axe.run({ runOnly: { type: 'tag', values: tags } })
    return result.violations
  }, TAGS)
