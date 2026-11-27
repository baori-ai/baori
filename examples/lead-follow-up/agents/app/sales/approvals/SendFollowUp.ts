import { Approval } from 'baori'

interface Seen {
  readonly draft: { readonly subject: string; readonly text: string }
  readonly contact: { readonly properties: { readonly email?: string } }
}

export class SendFollowUp extends Approval {
  readonly key = 'sendFollowUp'

  show(c: Seen): { recipient: string; subject: string; draft: string } {
    return {
      recipient: c.contact.properties.email ?? '',
      subject: c.draft.subject,
      draft: c.draft.text,
    }
  }
}
