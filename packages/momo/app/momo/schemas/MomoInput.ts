import { z } from 'zod'

export const MomoInput = z.strictObject({})
export type MomoInput = z.infer<typeof MomoInput>
