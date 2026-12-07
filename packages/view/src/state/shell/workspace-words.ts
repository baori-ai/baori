import type { ViewState } from '../view-state.js'

/** The mode the guard answered in a word from a fixed list, never the guard's own text. */
const modeWord = ({ mode, models }: Pick<ViewState, 'mode' | 'models'>): string => {
  if (models === 'live') return 'live models, real tokens'
  if (mode === 'fakes') return 'fakes'
  return mode === undefined ? 'starting' : 'live'
}

/** The workspace card's mode line, such as Local · fakes. No project name: the view is not given one. */
export const workspaceLine = (state: Pick<ViewState, 'mode' | 'models'>): string =>
  `Local · ${modeWord(state)}`

/** The sidebar footer's runtime line, such as Local runtime · fakes. */
export const runtimeLine = (state: Pick<ViewState, 'mode' | 'models'>): string =>
  `Local runtime · ${modeWord(state)}`
