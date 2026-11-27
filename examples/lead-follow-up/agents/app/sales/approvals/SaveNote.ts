import { Approval } from 'baori'

interface Seen {
  readonly contact: { readonly id: string }
  readonly draft: { readonly text: string }
}

export class SaveNote extends Approval {
  readonly key = 'saveNote'

  show(c: Seen): { contact: string; note: string } {
    return { contact: c.contact.id, note: `Follow-up sent: ${c.draft.text}` }
  }
}
