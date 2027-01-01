import { copyFileSync, mkdirSync, readFileSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

import type { Connections, Plan } from '@baori/contract'

import { compileModels, type ModelsInput } from '../src/models/compile-models.js'
import type { ModelSpecs } from '../src/models/define-models.js'
import type { ModelDriver } from '../src/models/registry.js'

const at = (path: string): string => fileURLToPath(new URL(path, import.meta.url))

export const shopRoot = at('../../../examples/acme-shop/agents')
export const shopModule = at('../../../examples/acme-shop/agents/app/support')

/** What a project on a local model is told when LOCAL_MODEL_URL is not set. */
export const START_LOCAL =
  'Start a local model server, then set LOCAL_MODEL_URL to its address in .env, for example http://127.0.0.1:11434.'

/** Writes the package of Baori's local model driver into a project that depends on it. */
export function addLocalDriver(root: string): void {
  const folder = join(root, 'node_modules/@baori/model-local')
  mkdirSync(folder, { recursive: true })
  copyFileSync(at('../../model-local/package.json'), join(folder, 'package.json'))
  const dependencies = { '@baori/model-local': '*' }
  writeFileSync(join(root, 'package.json'), JSON.stringify({ name: 'desk', dependencies }))
}

/** The compiled connection of a local model whose address is read from LOCAL_MODEL_URL. */
export const localConnections: Connections = {
  format: 1,
  connections: {
    local: {
      driver: 'local',
      settings: {},
      env: [{ setting: 'url', key: 'LOCAL_MODEL_URL', fallback: false }],
    },
  },
}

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
