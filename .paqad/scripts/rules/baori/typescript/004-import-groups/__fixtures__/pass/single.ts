import { join } from 'node:path'
import { helper } from './helper.js'

export function where(dir: string): string {
  return join(dir, helper())
}
