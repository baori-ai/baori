import { sign } from 'node:crypto'

export const run = (): unknown => sign("sha256", data, key)
