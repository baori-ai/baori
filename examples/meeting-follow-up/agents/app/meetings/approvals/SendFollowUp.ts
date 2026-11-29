import { Approval } from 'baori'

import type { Draft } from '../schemas/Meeting.js'

interface Seen {
  readonly draft: Draft
}

export class SendFollowUp extends Approval {
  readonly key = 'sendFollowUp'
  readonly canChange = ['message.subject']
  readonly changeKinds = { 'message.subject': 'text' } as const

  show(c: Seen): { message: Draft['message'] } {
    return { message: c.draft.message }
  }
}
