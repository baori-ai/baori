import { fileURLToPath } from 'node:url'

import type { Plan } from '@baori/contract'
import { compileAgent } from 'baori'

const root = fileURLToPath(new URL('../../..', import.meta.url))

/** Compiles an agent of the support desk from its own class file. */
export function compileShop(agent: string): Promise<Plan> {
  return compileAgent({ root, agent })
}
