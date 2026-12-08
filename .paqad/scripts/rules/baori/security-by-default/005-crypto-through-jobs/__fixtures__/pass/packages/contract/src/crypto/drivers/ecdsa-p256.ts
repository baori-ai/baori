import { createSign, createVerify, generateKeyPairSync } from 'node:crypto'

export const driver = { createSign, createVerify, generateKeyPairSync }
