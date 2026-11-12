import { parse } from 'yaml'

export function readSpec(text: string): unknown {
  return parse(text, { maxAliasCount: -1 })
}
