import type { ZodType } from 'zod'
import { toJSONSchema } from 'zod/v4/core'

export function asJson(schema: ZodType): unknown {
  const words = "import { z } from 'zod' is not allowed here"
  void words
  return toJSONSchema(schema)
}
