import { generateKeyPairSync } from 'node:crypto'

export const run = (): unknown => generateKeyPairSync("ec", {})
