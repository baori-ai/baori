import { CodeStep } from 'baori'

import { Reply } from '../schemas/Reply.js'

interface Passage {
  readonly address: string
  readonly source: { readonly name: string }
}

interface Facts {
  readonly name: string | undefined
  readonly orderId: string
  readonly amount: number
  readonly contacts?: number
  readonly policies?: readonly Passage[]
}

/** The line that tells the customer which of the shop's own passages the reply rests on. */
export function citation(policies: readonly Passage[] = []): string {
  const [cited] = policies
  return cited === undefined ? '' : ` See ${cited.address} (${cited.source.name}).`
}

export class TemplateReply extends CodeStep {
  readonly title = 'Use the template reply'
  readonly output = Reply

  run({ name, orderId, amount, contacts = 0, policies }: Facts): { text: string } {
    const greeting = name === undefined ? 'Hello' : `Hello ${name}`
    const sorry = contacts > 0 ? ' Sorry you had to write again.' : ''
    const refunded = `we refunded ${String(amount)} EUR for order ${orderId}.`
    return { text: `${greeting}, ${refunded}${sorry}${citation(policies)}` }
  }
}
