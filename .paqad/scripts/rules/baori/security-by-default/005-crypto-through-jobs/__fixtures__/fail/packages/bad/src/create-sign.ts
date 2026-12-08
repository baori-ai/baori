import { createSign } from 'node:crypto'

export const run = (): unknown => createSign("sha256")
