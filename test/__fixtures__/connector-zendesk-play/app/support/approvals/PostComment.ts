import { Approval } from 'baori'

export class PostComment extends Approval {
  override readonly key = 'postComment'

  override show(c: { readonly input: { readonly ticket: number } }): { ticket: number } {
    return { ticket: c.input.ticket }
  }
}
