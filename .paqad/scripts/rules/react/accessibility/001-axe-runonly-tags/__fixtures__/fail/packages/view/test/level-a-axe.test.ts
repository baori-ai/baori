import axe from 'axe-core'

export const checkDialog = async (): Promise<unknown> =>
  // every tag but the WCAG 2.1 level A one
  await axe.run({ runOnly: ['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa', 'best-practice'] })
