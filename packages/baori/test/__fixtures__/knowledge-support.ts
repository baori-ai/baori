import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

import type { Connections, Plan, Step } from '@baori/contract'

import type { ModelDriver } from '../../src/models/registry.js'
import { anthropicDriver, compileWith, modelConnections, refundPlan } from '../model-support.js'

const openaiDriver = (): ModelDriver =>
  (
    JSON.parse(
      readFileSync(
        fileURLToPath(new URL('../../../model-openai/package.json', import.meta.url)),
        'utf8',
      ),
    ) as { baori: ModelDriver }
  ).baori

const withOpenai: Connections = {
  format: 1,
  connections: {
    ...modelConnections.connections,
    openai: {
      driver: 'openai',
      settings: {},
      env: [{ setting: 'key', key: 'OPENAI_API_KEY', fallback: false }],
    },
  },
}

/** The refund plan with its policies search changed as given. */
export function pinnedPlan(change: Partial<Extract<Step, { kind: 'knowledge' }>>): Plan {
  const plan = refundPlan()
  const steps = plan.steps.map((step) =>
    step.kind === 'knowledge' ? { ...step, ...change } : step,
  )
  return { ...plan, steps } as Plan
}

export const compilePinned = (
  change: Partial<Extract<Step, { kind: 'knowledge' }>>,
): ReturnType<typeof compileWith> =>
  compileWith({
    drivers: [anthropicDriver(), openaiDriver()],
    connections: withOpenai,
    agents: [
      {
        agent: 'refund',
        plan: pinnedPlan(change),
        folder: fileURLToPath(
          new URL('../../../../examples/acme-shop/agents/app/support', import.meta.url),
        ),
      },
    ],
  })
