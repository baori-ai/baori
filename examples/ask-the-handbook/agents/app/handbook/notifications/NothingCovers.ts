import { Notification } from 'baori'

/** Tells the named team contact that the handbook has nothing on a question, so a person answers it. */
export class NothingCovers extends Notification {
  readonly title = 'Hand a question no document covers to a person'

  message(c: { readonly input: { readonly question: string } }): string {
    return `No handbook document covers this question: ${c.input.question}`
  }
}
