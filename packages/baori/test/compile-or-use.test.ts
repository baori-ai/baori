import assert from 'node:assert/strict'
import { existsSync, mkdirSync, writeFileSync } from 'node:fs'
import { join } from 'node:path'
import { test } from 'node:test'

import { buildProject } from '../src/cli/build/build-project.js'
import { compile, refuses } from './__fixtures__/compile.js'
import { copyOf } from './cli-support.js'

const gamma = `import { z } from 'zod'

import { Agent, type AgentFlow } from '../../../../../../src/index.js'
import { Prints } from '../../tools/shop.js'

export default class Gamma extends Agent {
  override readonly input = z.object({ size: z.number() })
  override readonly output = z.object({ said: z.string() })

  override flow(): AgentFlow {
    return this.step(Prints).output((c) => ({ said: c.prints.said }))
  }
}
`

const alpha = `import { z } from 'zod'

import { Agent, type AgentFlow } from '../../../../../../src/index.js'
import { BigRead } from '../../tools/shop.js'
import Gamma from '../gamma/Gamma.js'

export default class Alpha extends Agent {
  override readonly input = z.object({ size: z.number() })
  override readonly output = z.object({ said: z.string() })

  override flow(): AgentFlow {
    return this.step(Gamma)
      .orUse(BigRead)
      .output((c) => ({ said: c.gamma.said }))
  }
}
`

const gammaManifest =
  'name: gamma\nversion: 1.0.0\njob: Print.\nrisk: low\ntools:\n  prints: read\n'

void test('AC-8: building an agent with .step(SubAgent).orUse(Fallback) fails with the catalog code naming the line', async () => {
  const copy = copyOf('cli-shop')
  try {
    const agents = join(copy.root, 'app', 'agents')
    mkdirSync(join(agents, 'gamma'))
    writeFileSync(join(agents, 'gamma', 'Gamma.ts'), gamma)
    writeFileSync(join(agents, 'gamma', 'agent.yaml'), gammaManifest)
    writeFileSync(join(agents, 'alpha', 'Alpha.ts'), alpha)
    writeFileSync(
      join(agents, 'alpha', 'agent.yaml'),
      'name: alpha\nversion: 1.0.0\njob: Print.\nrisk: low\ntools:\n  big-read: read\nagents:\n  - gamma\n',
    )
    const message = await refuses(buildProject(copy.root), 'sub-agent-fallback')
    assert.match(
      message,
      /^Gamma on line \d+ of the Alpha flow .* is a sub-agent with \.orUse\(BigRead\)/,
    )
    assert.equal(existsSync(join(copy.root, '.baori', 'plans')), false)
  } finally {
    copy.drop()
  }
})

void test('AC-9, TD-01M6JRYPXQ: compiling a sub-agent line with .orUse gives the catalog code and no plan, so a silent drop fails', async () => {
  let plan: unknown
  const message = await refuses(
    compile('flows/sentences.ts', 'SubAgentFallback').then((compiled) => {
      plan = compiled
    }),
    'sub-agent-fallback',
  )
  assert.equal(plan, undefined)
  assert.match(message, /\.orUse\(LookUpTheOrder\)/)
})
