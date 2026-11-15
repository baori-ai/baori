import { z } from 'zod'

import { Tool, type In } from 'baori'

import type { Mail } from '../../fakes/mail.js'
import { Sent } from '../schemas/Lead.js'

export class SendFollowUpMail extends Tool {
  static readonly connection = 'mail'
  readonly key = 'sent'
  readonly title = 'Send the approved follow-up'
  readonly access = 'write'
  readonly input = z.object({ to: z.string().max(254), text: z.string().max(10000) })
  readonly output = Sent

  run({ to, text }: In<this>): Promise<Sent> {
    return this.connection<Mail>('mail').send(to, text)
  }
}
