import { hkdfSync } from 'node:crypto'

export const run = (): unknown => hkdfSync("sha256", key, salt, info, 32)
