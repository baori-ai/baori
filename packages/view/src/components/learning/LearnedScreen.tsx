import type { ReactElement } from 'react'

import type { LearningApi } from '../../data/learning/learning-api.js'
import { useLearned } from '../../hooks/learning/use-learned.js'
import { LearnedList } from './LearnedList.js'

export interface LearnedScreenProps {
  readonly api: LearningApi
  readonly set?: string
}

/** The console's learned list, read and changed through the API it is given. */
export const LearnedScreen = ({ api, set }: LearnedScreenProps): ReactElement => {
  const learned = useLearned(api, set)
  return (
    <LearnedList
      state={learned.state}
      more={learned.more}
      toggleVersions={learned.toggleVersions}
      change={learned.change}
    />
  )
}
