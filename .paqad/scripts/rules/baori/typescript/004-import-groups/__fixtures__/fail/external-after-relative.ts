import { join } from 'node:path'
import { explain } from './explain.js'
import { parse } from 'yaml'

export function load(dir: string): unknown {
  explain(dir)
  return parse(join(dir, 'agent.yaml'))
}
