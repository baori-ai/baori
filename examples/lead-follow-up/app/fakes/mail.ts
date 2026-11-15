import type { Sent } from '../sales/schemas/Lead.js'

const outbox: Sent[] = []

/** The mail send, held by the fake host until the email connector lands: it records each send in an outbox. */
export const mail = {
  send(to: string, text: string): Promise<Sent> {
    const sent = {
      id: `mail-${String(outbox.length + 1)}`,
      to,
      text,
      sentAt: new Date().toISOString(),
    }
    outbox.push(sent)
    return Promise.resolve(sent)
  },
  sent(): readonly Sent[] {
    return [...outbox]
  },
}

/** The mail send as a tool reaches it through this.connection(). */
export type Mail = typeof mail
