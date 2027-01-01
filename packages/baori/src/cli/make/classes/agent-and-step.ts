import type { ClassKind } from './kind.js'

const agentClass = `import { z } from 'zod'

import { Agent, type AgentFlow } from 'baori'

import { Start{{name}} } from '{{steps}}/Start{{name}}.js'

/** Named for the matter it handles, a noun, such as Refund. */
export default class {{name}} extends Agent {
  readonly title = '{{title}}'
  readonly input = z.strictObject({ text: z.string().max(2000) })
  readonly output = z.object({ text: z.string() })

  flow(): AgentFlow {
    return this.step(Start{{name}})
      .with((c) => ({ text: c.input.text }))
      .output((c) => ({ text: c.start{{name}} }))
  }
}
`

const agentYaml = `# yaml-language-server: $schema=https://baori.ai/schema/agent.json
name: {{grant}}
version: 0.1.0
description: '{{title}}'
status: draft
job: Say in one sentence what this agent does.
never: []
entry: [http]
risk: high # low | medium | high; high until you have looked at it
connections: []
budget:
  run: { money: { amount: 0.05, currency: EUR } }
`

const stepClass = `import { z } from 'zod'

import { CodeStep } from 'baori'

/** Named for what it does, a verb and its object, such as ScoreRisk. */
export class {{name}} extends CodeStep {
  readonly key = '{{key}}'
  readonly title = '{{title}}'
  readonly output = z.object({ text: z.string() })

  run({ text }: { readonly text: string }): { text: string } {
    return { text: text.trim() }
  }
}
`

/** make:step: a step of plain code with one field in and one field out. */
export const stepKind: ClassKind = {
  kind: 'step',
  folder: 'steps',
  stubs: [{ name: 'step.ts', text: stepClass }],
  next: [
    'Add it to the flow of your agent:',
    '  .step({{name}}).with((c) => ({ text: c.input.text }))',
  ],
}

/** make:agent: an agent that builds as written, with its manifest and its first step. */
export const agentKind: ClassKind = {
  kind: 'agent',
  folder: 'agents',
  stubs: [
    { name: 'agent.ts', text: agentClass },
    { name: 'agent.yaml', text: agentYaml },
  ],
  next: [
    'Say its job in agent.yaml. To call it over HTTP, add to entries/agents.ts:',
    "  import {{name}} from '../{{module}}/agents/{{grant}}/{{name}}.js'",
    "  entry(['http'], {{name}})",
  ],
}
