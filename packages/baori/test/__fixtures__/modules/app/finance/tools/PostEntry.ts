import { z } from 'zod'

import { Tool } from '../../../../../../src/index.js'

export class PostEntry extends Tool {
  static override readonly connection = 'books'
  override readonly key = 'entry'
  override readonly input = z.strictObject({ text: z.string() })
  override readonly output = z.object({ posted: z.boolean() })
}
