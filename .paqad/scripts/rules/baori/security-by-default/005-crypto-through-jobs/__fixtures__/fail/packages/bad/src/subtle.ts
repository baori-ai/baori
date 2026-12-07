import { webcrypto } from 'node:crypto'

export const run = (): unknown => webcrypto.subtle.digest('SHA-256', data)
