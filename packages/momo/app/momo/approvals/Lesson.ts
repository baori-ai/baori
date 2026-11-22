import { Approval } from 'baori'

interface Seen {
  readonly lessonsPropose: { readonly card: Readonly<Record<string, unknown>> }
}

/** One approval per proposal: the card shows the lesson, its evidence and its proof, never a person. */
export class Lesson extends Approval {
  override readonly key = 'lesson'

  override show(c: Seen): Readonly<Record<string, unknown>> {
    return c.lessonsPropose.card
  }
}
