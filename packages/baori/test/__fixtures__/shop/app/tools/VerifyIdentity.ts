import { z } from 'zod'

import { Tool } from '../../../../../src/index.js'

export class VerifyIdentity extends Tool {
  override readonly slow = true
  override readonly input = z.strictObject({ personId: z.string() })
  override readonly output = z.object({ verified: z.boolean() })
}
