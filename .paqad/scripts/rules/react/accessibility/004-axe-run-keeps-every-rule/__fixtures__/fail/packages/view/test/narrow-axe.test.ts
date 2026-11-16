declare const axe: { run: (context: object, options: object) => Promise<unknown> }

export const audit = async (): Promise<unknown> =>
  axe.run({ include: [['main']], exclude: [['#diagram']] }, { runOnly: ['wcag2a'] })
