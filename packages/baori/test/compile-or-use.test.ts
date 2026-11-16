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
  override readonly input = z.strictObject({ size: z.number() })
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
  override readonly input = z.strictObject({ size: z.number() })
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

void test('AC-8: building an agent with .step(SubAgent).orUse(Fallback) fails with the catalog code naming the file and line', async () => {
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
      /^Gamma on line 1 of the Alpha flow .* in app\/agents\/alpha\/Alpha\.ts is a sub-agent with \.orUse\(BigRead\)/,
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

const nestedGamma = `import { z } from 'zod'

import { Agent, type AgentFlow } from '../../../../../../src/index.js'
import { BigRead } from '../../tools/shop.js'
import Delta from '../delta/Delta.js'

export default class Gamma extends Agent {
  override readonly input = z.strictObject({ size: z.number() })
  override readonly output = z.object({ said: z.string() })

  override flow(): AgentFlow {
    return this.step(Delta)
      .orUse(BigRead)
      .output((c) => ({ said: c.delta.said }))
  }
}
`

const plainAlpha = alpha
  .replace('\n      .orUse(BigRead)', '')
  .replace("import { BigRead } from '../../tools/shop.js'\n", '')

void test('AC-8: a sub-agent line with .orUse inside a sub-agent names the class file of that sub-agent', async () => {
  const copy = copyOf('cli-shop')
  try {
    const agents = join(copy.root, 'app', 'agents')
    for (const [name, source] of [
      ['gamma', nestedGamma],
      ['delta', gamma.replace('class Gamma', 'class Delta')],
    ] as const) {
      mkdirSync(join(agents, name))
      writeFileSync(
        join(agents, name, `${name[0]?.toUpperCase() ?? ''}${name.slice(1)}.ts`),
        source,
      )
    }
    writeFileSync(join(agents, 'delta', 'agent.yaml'), gammaManifest.replace('gamma', 'delta'))
    writeFileSync(
      join(agents, 'gamma', 'agent.yaml'),
      'name: gamma\nversion: 1.0.0\njob: Print.\nrisk: low\ntools:\n  big-read: read\n  prints: read\nagents:\n  - delta\n',
    )
    writeFileSync(join(agents, 'alpha', 'Alpha.ts'), plainAlpha)
    writeFileSync(
      join(agents, 'alpha', 'agent.yaml'),
      'name: alpha\nversion: 1.0.0\njob: Print.\nrisk: low\ntools:\n  big-read: read\n  prints: read\nagents:\n  - gamma\n  - delta\n',
    )
    const message = await refuses(buildProject(copy.root), 'sub-agent-fallback')
    assert.match(
      message,
      /^In Gamma on line 1 of the Alpha flow .*: Delta on line 1 of the Gamma flow .* in app\/agents\/gamma\/Gamma\.ts is a sub-agent/,
    )
  } finally {
    copy.drop()
  }
})
