import { createCipheriv } from 'node:crypto'

export const run = (): unknown => createCipheriv("aes-256-gcm", key, iv)
