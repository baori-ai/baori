import type { CatalogCode } from '../src/index.js'
import { runConfig } from '../src/compile/config/run-config.js'
import { compileWith, refundPlan, shopSpecs } from './model-support.js'
import { within } from './config-support.js'

type Case = readonly [CatalogCode, string, () => Promise<unknown>]

const later =
  (run: () => unknown): (() => Promise<unknown>) =>
  async (): Promise<unknown> => {
    await Promise.resolve()
    return run()
  }

export const modelCases: readonly Case[] = [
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
    'model-undeclared-id',
    'AC-13: a model id the driver does not declare',
    later(() => compileWith({ specs: { ...shopSpecs, cheap: ['anthropic:claude-haiku-latest'] } })),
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
]
