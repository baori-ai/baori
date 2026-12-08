import { generateKeyPair } from 'node:crypto'

export const run = (): unknown => generateKeyPair("ec", {})
