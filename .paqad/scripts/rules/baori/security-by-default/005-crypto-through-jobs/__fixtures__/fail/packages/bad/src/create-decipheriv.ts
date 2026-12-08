import { createDecipheriv } from 'node:crypto'

export const run = (): unknown => createDecipheriv("aes-256-gcm", key, iv)
