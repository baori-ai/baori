import type { ReactElement } from 'react'

import type { BoardApi } from '../../data/brain/board-api.js'
import { BoardView } from './BoardView.js'
import { useBoard } from './use-board.js'

/** The See board of the console: the slot Z mounts at the Brain route. */
export const BrainBoard = ({ api }: { readonly api: BoardApi }): ReactElement => {
  const { phase, retry } = useBoard(api)
  return <BoardView phase={phase} onRetry={retry} />
}
