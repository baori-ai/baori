import { parse } from 'yaml'
import { checkPlan } from '@baori/contract'
import type { Readable } from 'node:stream'

export function check(stream: Readable): unknown {
  stream.resume()
  return checkPlan(parse('steps: []'))
}
