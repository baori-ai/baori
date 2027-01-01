import type { ClassKind } from './kind.js'

const toolClass = `import { z } from 'zod'

import { Tool, type In } from 'baori'

/** Named for what it does, a verb and its object, such as LookupOrder. */
export class {{name}} extends Tool {
  readonly key = '{{key}}'
  readonly title = '{{title}}'
  readonly access = 'read'
  readonly input = z.strictObject({ id: z.string() })
  readonly output = z.object({ id: z.string(), found: z.boolean() })

  run({ id }: In<this>): { id: string; found: boolean } {
    return { id, found: id !== '' }
  }
}
`

const approvalClass = `import { Approval } from 'baori'

interface Seen {
  readonly input: { readonly text: string }
}

/** Named for the decision that is asked, such as LargeRefund. */
export class {{name}} extends Approval {
  readonly key = '{{key}}'
  readonly title = '{{title}}'

  show(c: Seen): { text: string } {
    return { text: c.input.text }
  }
}
`

/** make:tool: a read that answers by itself, until a person gives it a connection. */
export const toolKind: ClassKind = {
  kind: 'tool',
  folder: 'tools',
  stubs: [{ name: 'tool.ts', text: toolClass }],
  next: [
    'Add it to the flow of your agent and grant it in agent.yaml:',
    '  .step({{name}}).with((c) => ({ id: c.input.text }))',
    '  tools: { {{grant}}: read }',
    "A tool that changes something needs access = 'write' here and in agent.yaml.",
  ],
}

/** make:approval: what a person sees before the write that follows it. */
export const approvalKind: ClassKind = {
  kind: 'approval',
  folder: 'approvals',
  stubs: [{ name: 'approval.ts', text: approvalClass }],
  next: [
    'Add it to the flow of your agent, before the write it is about:',
    '  .approval({{name}}).withinDays(2)',
    'Say in agent.yaml who approves, by a role of config/approvers.ts:',
    '  approvals: { {{key}}: { approvers: [support-lead], email: true } }',
  ],
}
