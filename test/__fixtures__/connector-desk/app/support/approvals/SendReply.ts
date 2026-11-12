import { Approval } from 'baori'

export class SendReply extends Approval {
  override readonly key = 'sendReply'

  override show(c: { readonly input: { readonly id: string; readonly body: string } }): {
    id: string
    body: string
  } {
    return { id: c.input.id, body: c.input.body }
  }
}
