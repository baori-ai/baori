import { createVerify } from 'node:crypto'

export const run = (): unknown => createVerify("sha256")
