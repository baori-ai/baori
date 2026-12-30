import { cpSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

import { liveStart } from '../src/cli/dev/live.js'
import type { CatalogCode } from '../src/index.js'
import { runConfig } from '../src/compile/config/run-config.js'
import {
  compatibleConnections,
  compatibleDriver,
  compileWith,
  modelConnections,
  refundPlan,
  shopSpecs,
} from './model-support.js'
import { within } from './config-support.js'
import { skillCases } from './cases/cli/skill-error-cases.js'
import { checkMeaning } from '../src/store/knowledge-meaning.js'
import { compilePinned, pinnedPlan } from './__fixtures__/knowledge-support.js'

type Case = readonly [CatalogCode, string, () => Promise<unknown>]

const later =
  (run: () => unknown): (() => Promise<unknown>) =>
  async (): Promise<unknown> => {
    await Promise.resolve()
    return run()
  }

const contract = fileURLToPath(new URL('../../contract/examples/', import.meta.url))

function liveIn(models: boolean): void {
  const root = mkdtempSync(join(tmpdir(), 'baori-live-case-'))
  try {
    mkdirSync(join(root, '.baori', 'plans'), { recursive: true })
    if (models) cpSync(join(contract, 'models', 'models.json'), join(root, '.baori', 'models.json'))
    cpSync(join(contract, 'refund', 'plan.json'), join(root, '.baori', 'plans', 'refund.json'))
    writeFileSync(join(root, '.baori', 'connections.json'), JSON.stringify(modelConnections))
    liveStart(root, { plans: [refundPlan()] }, {})
  } finally {
    rmSync(root, { recursive: true, force: true })
  }
}

export const modelCases: readonly Case[] = [
  ...skillCases,
  [
    'model-unanswered',
    'AC-13: a manifest model name no config/models.ts entry answers',
    later(() => compileWith({ specs: { cheap: shopSpecs.cheap ?? [] } })),
  ],
  [
    'model-currency',
    'AC-13: a price in a currency other than the budget currency',
    later(() =>
      compileWith({ specs: { ...shopSpecs, cheap: ['anthropic:claude-haiku-4-5-20251001'] } }),
    ),
  ],
  [
    'embedding-undeclared',
    'AC-17: a knowledge set pinned to an embedding model no driver declares',
    later(() => compilePinned({ embedding: 'openai:text-embedding-ada-002' })),
  ],
  [
    'embedding-meaning-undeclared',
    'AC-40: a knowledge set pinned to an embedding model while no storage driver declares meaning',
    later(() => {
      checkMeaning([{ plan: pinnedPlan({ embedding: 'openai:text-embedding-3-small' }) }], [])
    }),
  ],
  [
    'shaping-unknown-list',
    'AC-38: a knowledge set shaping with a model list config/models.ts does not list',
    later(() => compilePinned({ modelShaping: true, shapingModels: 'summaries' })),
  ],
  [
    'model-undeclared-id',
    'AC-13: a model id the driver does not declare',
    later(() => compileWith({ specs: { ...shopSpecs, cheap: ['anthropic:claude-haiku-latest'] } })),
  ],
  [
    'model-unpriced',
    'AC-7: a model of an open driver named without a price',
    later(() =>
      compileWith({
        drivers: [compatibleDriver()],
        connections: compatibleConnections,
        specs: { cheap: ['compatible:llama-3.3-70b'] },
      }),
    ),
  ],
  [
    'prompt-missing',
    'AC-13: a prompt file that is not in the module folder',
    later(() =>
      compileWith({
        agents: [{ agent: 'refund', plan: refundPlan(), folder: '/nowhere' }],
      }),
    ),
  ],
  [
    'model-unknown-driver',
    'a model whose driver no installed package declares',
    later(() => compileWith({ specs: { ...shopSpecs, cheap: ['openai:gpt-5'] } })),
  ],
  [
    'model-connection',
    'a model through a connection config/connections.ts does not declare',
    later(() => compileWith({ connections: { format: 1, connections: {} } })),
  ],
  [
    'models-outside-file',
    'a defineModels call outside config/models.ts',
    (): Promise<unknown> =>
      within(
        {
          'config/app.ts': "import { defineModels } from 'BAORI'\n\ndefineModels({ cheap: [] })\n",
        },
        (root) => runConfig(root),
      ),
  ],
  [
    'dev-live-grey',
    'AC-16: dev --live with a grey model connection',
    later(() => {
      liveIn(true)
    }),
  ],
  [
    'dev-live-no-models',
    'dev --live with no models file',
    later(() => {
      liveIn(false)
    }),
  ],
]
