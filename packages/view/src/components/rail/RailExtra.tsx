import type { ReactElement } from 'react'

import { guardBoardApi } from '../../data/brain/board-api.js'
import { guardLearning } from '../../data/learning/learning-api.js'
import { BrainBoard } from '../brain/BrainBoard.js'
import { LearnedScreen } from '../learning/LearnedScreen.js'

const learning = guardLearning()
const board = guardBoardApi()

/** The learned list and the See board, each in its own section below the runs. */
export const RailExtra = (): ReactElement => (
  <>
    <LearnedScreen api={learning} />
    <BrainBoard api={board} />
  </>
)
