import { Agent, type AgentFlow } from 'baori'

import { Handbook } from '../../knowledge/Handbook.js'
import { NothingCovers } from '../../notifications/NothingCovers.js'
import { Answer } from '../../schemas/Answer.js'
import { Question } from '../../schemas/Question.js'
import { AnswerQuestion } from '../../steps/AnswerQuestion.js'
import { TellAsker } from '../../steps/TellAsker.js'

export default class AskTheHandbook extends Agent {
  readonly title = 'Answer a staff question from the handbook, naming the document'
  readonly input = Question
  readonly output = Answer

  flow(): AgentFlow {
    return this.search(Handbook)
      .for((c) => c.input.question)
      .notify(NothingCovers)
      .when((c) => c.handbook.length === 0)
      .step(TellAsker)
      .with(() => ({}))
      .when((c) => c.handbook.length === 0)
      .stopUnless((c) => c.handbook.length > 0)
      .orHandOver('people-team')
      .step(AnswerQuestion)
      .with((c) => ({ question: c.input.question, handbook: c.handbook }))
      .output((c) => ({ answer: c.answer.text, source: c.answer.source }))
  }
}
