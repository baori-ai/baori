import { parse } from 'yaml'

export function readAgent(text: string): unknown {
  return parse(text, { maxAliasCount: 50, uniqueKeys: true })
}
