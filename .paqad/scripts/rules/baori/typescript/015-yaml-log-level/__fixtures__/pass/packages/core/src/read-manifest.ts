import { parse } from 'yaml'

export function readManifest(text: string): unknown {
  return parse(text, { logLevel: 'error' })
}
