import type { ClassKind } from './kind.js'

const notificationClass = `import { Notification } from 'baori'

interface Seen {
  readonly input: { readonly text: string }
}

/** Named for what happened, in the past tense, such as RefundIssued. */
export class {{name}} extends Notification {
  readonly key = '{{key}}'
  readonly title = '{{title}}'

  message(c: Seen): string {
    return \`{{title}}: \${c.input.text}\`
  }
}
`

const eventClass = `import { z } from 'zod'

import { Event } from 'baori'

/** Named for what happened outside, in the past tense, such as CustomerReplied. */
export class {{name}} extends Event {
  readonly key = '{{key}}'
  readonly title = '{{title}}'
  readonly source = '{{grant}}'
  readonly payload = z.object({ id: z.string() })
}
`

/** make:notification: a message to people, whose channels agent.yaml names. */
export const notificationKind: ClassKind = {
  kind: 'notification',
  folder: 'notifications',
  stubs: [{ name: 'notification.ts', text: notificationClass }],
  next: [
    'Add it to the flow of your agent and name its channel in agent.yaml:',
    '  .notify({{name}})',
    "  notifications: { {{grant}}: { slack: '#support', dataClasses: [internal] } }",
  ],
}

/** make:event: something outside that a flow waits for. */
export const eventKind: ClassKind = {
  kind: 'event',
  folder: 'events',
  stubs: [{ name: 'event.ts', text: eventClass }],
  next: [
    'Set source to the webhook the event comes from, then wait for it in the flow of your agent:',
    "  .waitFor({{name}}, { within: '24h', otherwise: 'fail' })",
  ],
}
