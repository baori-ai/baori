import type { Page } from 'playwright'

export const UNJUDGED_BY_AXE = 'main, svg.diagram'

export const axeFindings = async (page: Page): Promise<string[]> =>
  page.evaluate(async (unjudged) => {
    const axe = (globalThis as never as { axe: { run: (context: Document, options: object) => Promise<{ violations: { id: string }[]; incomplete: { id: string; nodes: { element?: Element }[] }[] }> } }).axe
    const { violations, incomplete } = await axe.run(document, { elementRef: true })
    const judged = incomplete.filter((result) => result.nodes.some((node) => node.element?.closest(unjudged) === null))
    return [...violations, ...judged].map((r) => r.id)
  }, UNJUDGED_BY_AXE)
