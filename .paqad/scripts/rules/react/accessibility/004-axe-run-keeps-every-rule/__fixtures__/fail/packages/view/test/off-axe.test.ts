declare const axe: { run: (context: Document, options: object) => Promise<unknown> }

export const audit = async (): Promise<unknown> =>
  axe.run(document, {
    runOnly: { type: 'tag', values: ['wcag2a'] },
    rules: { 'color-contrast': { enabled: false } },
  })
