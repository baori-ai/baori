declare const axe: { run: (context: Document, options: object) => Promise<unknown> }

export const audit = async (): Promise<unknown> =>
  axe.run(document, {
    // The owner ruled this off for the diagram SVG: D-01M77TS1A72KHP6NPM2FX9KXPA
    rules: { 'color-contrast': { enabled: false } },
  })
