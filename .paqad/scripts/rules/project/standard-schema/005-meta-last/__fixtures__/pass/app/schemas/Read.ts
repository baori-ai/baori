import { z } from 'zod'

const name = z.string().meta({ description: 'a name' })

export const described = name.meta()?.description
export const Name = name
