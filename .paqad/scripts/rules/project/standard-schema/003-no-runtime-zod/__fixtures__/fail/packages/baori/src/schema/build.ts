import { z } from 'zod'

export function emptyObject(): unknown {
  const shape = z.object({})
  return shape
}
