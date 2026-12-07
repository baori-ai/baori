import { createHmac } from 'node:crypto'

export const run = (): unknown => createHmac("sha256", key)
