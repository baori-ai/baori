import { z } from 'zod'

import { CodeStep } from 'baori'

/** The team contact a question nothing covers goes to, named to the asker. */
export const contact = 'the people team (sam@example.com)'

const Told = z.object({ told: z.string() })

export class TellAsker extends CodeStep {
  readonly key = 'told'
  readonly title = 'Tell the asker the question went to the team contact'
  readonly output = Told

  run(): z.infer<typeof Told> {
    return {
      told: `No document covers your question, so it went to ${contact}, who will answer it.`,
    }
  }
}
