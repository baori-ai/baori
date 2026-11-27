import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

import type { Connections, Plan } from '@baori/contract'

import { compileModels, type ModelsInput } from '../src/models/compile-models.js'
import type { ModelSpecs } from '../src/models/define-models.js'
import type { ModelDriver } from '../src/models/registry.js'

const at = (path: string): string => fileURLToPath(new URL(path, import.meta.url))

export const shopRoot = at('../../../examples/acme-shop/agents')
export const shopModule = at('../../../examples/acme-shop/agents/app/support')

export const refundPlan = (): Plan =>
  JSON.parse(readFileSync(at('../../contract/examples/refund/plan.json'), 'utf8')) as Plan

export const anthropicDriver = (): ModelDriver =>
  (
    JSON.parse(readFileSync(at('../../model-anthropic/package.json'), 'utf8')) as {
      baori: ModelDriver
    }
  ).baori

export const compatibleDriver = (): ModelDriver =>
  (
    JSON.parse(readFileSync(at('../../model-compatible/package.json'), 'utf8')) as {
      baori: ModelDriver
    }
  ).baori

export const compatibleConnections: Connections = {
  format: 1,
  connections: {
    compatible: {
      driver: 'compatible',
      settings: { url: 'https://api.mistral.ai/v1' },
      env: [{ setting: 'key', key: 'MISTRAL_API_KEY', fallback: false }],
      hosts: ['api.mistral.ai'],
    },
  },
}

export const modelConnections: Connections = {
  format: 1,
  connections: {
    anthropic: {
      driver: 'anthropic',
      settings: {},
      env: [{ setting: 'key', key: 'ANTHROPIC_API_KEY', fallback: false }],
    },
  },
}

const eur = { in: 1, out: 5, currency: 'EUR' }

export const shopSpecs: ModelSpecs = {
  cheap: [{ model: 'anthropic:claude-haiku-4-5-20251001', price: eur }],
  strong: [{ model: 'anthropic:claude-sonnet-4-5-20250929', price: eur }],
}

export function compileWith(change: Partial<ModelsInput>): ReturnType<typeof compileModels> {
  return compileModels({
    specs: shopSpecs,
    drivers: [anthropicDriver()],
    connections: modelConnections,
    agents: [{ agent: 'refund', plan: refundPlan(), folder: shopModule }],
    ...change,
  })
}
