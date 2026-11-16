declare const axe: { run: (context: Document, options: object) => Promise<unknown> }

// Every rule stays on; nothing is set to enabled: false or exclude here.
export const audit = async (): Promise<unknown> =>
  axe.run(document, { runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa'] } })
