import type { Connections } from '@baori/contract'

import type { CatalogCode } from '../../src/index.js'
import { checkBuiltInGrants } from '../../src/connectors/grants.js'
import { compileBrain, defineBrain, takeBrain } from '../../src/brain/define-brain.js'
import {
  compileLearning,
  defineLearning,
  takeLearning,
} from '../../src/learning/define-learning.js'
import { compileUsage } from '../../src/usage/define-usage.js'

type Case = readonly [CatalogCode, string, () => Promise<unknown>]

const connections: Connections = {
  format: 1,
  connections: {
    jira: { driver: 'http', settings: {}, env: [], hosts: ['acme.atlassian.net'] },
  },
}

const later = (run: () => unknown) => async (): Promise<unknown> => {
  await Promise.resolve()
  return run()
}

const learning = (declared: unknown) => later(() => compileLearning(declared, connections))

const brain = (declared: unknown) => later(() => compileBrain(declared, connections))

const signup = { group: 'customers', states: ['new'] } as const

/** The usage, learning and Brain settings entries of the catalog, each raised by the settings it refuses. */
export const phaseHCases: readonly Case[] = [
  [
    'connector-builtin-customer',
    'a customer agent granted a baori tool',
    later(() => {
      checkBuiltInGrants(
        {
          agent: 'desk',
          file: 'app/support/agents/desk/agent.yaml',
          manifest: {
            name: 'desk',
            version: '1.0.0',
            job: 'Answer.',
            risk: 'low',
            tools: { 'baori/runs-signals': 'read' },
          },
        },
        connections,
      )
    }),
  ],
  [
    'usage-unknown-connection',
    'a knowledge home on a connection the project does not hold',
    later(() => compileUsage({ knowledge: { policies: { home: 'missing' } } }, connections)),
  ],
  [
    'usage-no-document-home',
    'a knowledge home on a connection that cannot keep documents',
    later(() => compileUsage({ knowledge: { policies: { home: 'jira' } } }, connections)),
  ],
  [
    'usage-memory-home',
    'memory homed off the run database',
    later(() => compileUsage({ memory: { home: 'jira' } }, connections)),
  ],
  [
    'learning-unknown-connection',
    'tickets sent to an unknown connection',
    learning({ tickets: 'github' }),
  ],
  [
    'learning-surprising-no-tuners',
    'a surprising setting with no tuners',
    learning({ surprising: { refund: { anomalyFactor: 3 } } }),
  ],
  [
    'learning-bad-surprising',
    'a surprising anomaly factor of 1',
    learning({ tuners: ['owner'], surprising: { refund: { anomalyFactor: 1 } } }),
  ],
  ['learning-bad-agents', 'learning agents that are not a list', learning({ agents: 'refund' })],
  ['learning-bad-zone', 'a learning zone that is no time zone', learning({ zone: 'Nowhere/Land' })],
  [
    'learning-outside-file',
    'defineLearning outside config/learning.ts',
    later(() => {
      defineLearning({ tuners: ['owner'] })
      return takeLearning('config/connections.ts')
    }),
  ],
  [
    'brain-unknown-group',
    'a kind under no group',
    brain({ kinds: { lead: { group: 'sales', states: ['new'] } } }),
  ],
  [
    'brain-no-states',
    'a kind with no states',
    brain({ kinds: { signup: { ...signup, states: [] } } }),
  ],
  [
    'brain-unknown-connection',
    'a Brain input on an unknown connection',
    brain({
      kinds: { signup },
      inputs: [{ connection: 'stripe', events: ['signup'], tool: 'stripe' }],
    }),
  ],
  [
    'brain-outside-file',
    'defineBrain outside config/brain.ts',
    later(() => {
      defineBrain({ kinds: { signup } })
      return takeBrain('config/other.ts')
    }),
  ],
]
