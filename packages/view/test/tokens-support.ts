import { readFileSync } from 'node:fs'
import { join } from 'node:path'

import { packageRoot } from './bundle-support.js'

export const tokensCss = (): string =>
  readFileSync(join(packageRoot, '../tokens/src/tokens.css'), 'utf8') +
  readFileSync(join(packageRoot, 'src/tokens.css'), 'utf8')

export const tokenValue = (name: string): string => {
  const found = new RegExp(`${name}:\\s*([^;]+);`).exec(tokensCss())?.[1]
  if (found === undefined) throw new Error(`no token ${name}`)
  return found.trim()
}
