import { AI } from 'baori/testing'

import { documentOf } from '../handbook/steps/citation.js'
import { AnswerQuestion } from '../handbook/steps/AnswerQuestion.js'

AI.fake(AnswerQuestion, ({ handbook }) => {
  const source = documentOf(handbook)
  return { text: `${handbook[0]?.text ?? ''} Source: ${source}`, source }
})
