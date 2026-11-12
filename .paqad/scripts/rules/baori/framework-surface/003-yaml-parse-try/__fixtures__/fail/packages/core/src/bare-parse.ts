import { parse } from 'yaml'
import { readFileSync } from 'node:fs'

export function readAgent(file: string): unknown {
  return parse(readFileSync(file, 'utf8'))
}
