import { Approval } from 'baori'

export class OpenIssue extends Approval {
  override readonly key = 'openIssue'

  override show(c: { readonly input: { readonly title: string } }): { title: string } {
    return { title: c.input.title }
  }
}
