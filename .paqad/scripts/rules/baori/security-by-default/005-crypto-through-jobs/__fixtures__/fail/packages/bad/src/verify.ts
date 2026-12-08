import { verify } from 'node:crypto'

export const run = (): unknown => verify("sha256", data, key, sig)
