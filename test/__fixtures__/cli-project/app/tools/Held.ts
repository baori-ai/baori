import { Tool } from 'baori'
import { z } from 'zod'

const word = z.object({ word: z.string() })

export class Held extends Tool {
  override readonly key = 'held'
  override readonly input = word
  override readonly output = word

  override run(ask: z.infer<typeof word>): Promise<unknown> {
    return Promise.resolve(ask)
  }
}
