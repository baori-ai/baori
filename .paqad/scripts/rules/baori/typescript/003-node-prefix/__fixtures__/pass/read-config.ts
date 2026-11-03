import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import { parse } from 'yaml'

export function readConfig(dir: string): unknown {
  const fsName = 'fs'
  return parse(readFileSync(join(dir, `${fsName}.yaml`), 'utf8'))
}
