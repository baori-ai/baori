import assert from 'node:assert/strict'
import { test } from 'node:test'

import { writeConfigFiles } from '../src/cli/build/config-files.js'
import { runConfig } from '../src/compile/config/run-config.js'
import { connectionsFile, within } from './config-support.js'

const brainFile = (body: string): string =>
  `import { defineBrain } from 'BAORI'\n\nexport const b = defineBrain(${body})\n`

const compiledWith = (brain: string, withHubSpot = true) =>
  within(
    {
      'config/connections.ts': connectionsFile(
        withHubSpot ? "{ hubspot: { driver: 'http', hosts: ['api.hubapi.com'] } }" : '{}',
      ),
      'config/brain.ts': brainFile(brain),
    },
    async (root) => {
      const compiled = await runConfig(root)
      writeConfigFiles(root, compiled)
      return compiled
    },
  )

const refusedWith = (brain: string, code: string, withHubSpot = true) =>
  assert.rejects(compiledWith(brain, withHubSpot), (error: unknown) => {
    assert.equal((error as { code?: string }).code, code)
    return true
  })

// @obligation AC-89
void test('AC-89: kinds sit under the eight groups', async () => {
  const compiled = await compiledWith(
    "{ kinds: { signup: { group: 'customers', states: ['new', 'active'], personal: ['email'] } } }",
  )
  const brain = compiled.brain as { kinds: Record<string, { group: string }> }
  assert.equal(brain.kinds.signup?.group, 'customers')
  await refusedWith(
    "{ kinds: { lead: { group: 'sales', states: ['new'] } } }",
    'brain-unknown-group',
  )
  await refusedWith("{ kinds: { signup: { group: 'customers', states: [] } } }", 'brain-no-states')
})

void test('AC-89: an input on a connection the project does not hold is refused', () =>
  refusedWith(
    "{ kinds: { signup: { group: 'customers', states: ['new'] } }, " +
      "inputs: [{ connection: 'stripe', events: ['signup'], tool: 'stripe' }] }",
    'brain-unknown-connection',
  ))

void test('AC-89: defineBrain outside config/brain.ts is refused', () =>
  assert.rejects(
    within(
      {
        'config/connections.ts': connectionsFile('{}'),
        'config/other.ts':
          "import { defineBrain } from 'BAORI'\n\n" +
          "export const b = defineBrain({ kinds: { a: { group: 'rules', states: ['x'] } } })\n",
      },
      (root) => runConfig(root),
    ),
    (error: unknown) =>
      (error as Error).message.includes('defineBrain was called in config/other.ts'),
  ))
