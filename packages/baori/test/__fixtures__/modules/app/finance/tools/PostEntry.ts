import { z } from 'zod'

import { Tool } from '../../../../../../src/index.js'

export class PostEntry extends Tool {
  override readonly key = 'entry'
  override readonly input = z.object({ text: z.string() })
  override readonly output = z.object({ posted: z.boolean() })
}
