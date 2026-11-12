import { parseArgs } from 'node:util'

export function flags(args: string[]) {
  const parsed = parseArgs({ args, options: {}, strict: false })
  return parsed.values
}
