import { describe } from './describe.js'

export { createHash } from 'crypto'

export async function loadZlib(): Promise<unknown> {
  describe('zlib')
  return import('zlib')
}
