import { capitalise } from '../words.js'

interface StampedBeat {
  readonly kind: string
  readonly focus: string
  readonly stamps: readonly { readonly text: string }[]
}

const DECLINED = 'declined by '

/** Who answered the approval a decision beat asks for, read from the answer beat that follows. */
export const answererOf = (beats: readonly StampedBeat[], index: number): string | undefined => {
  const asked = beats[index]
  const answer = beats
    .slice(index + 1)
    .find(({ kind, focus }) => kind === 'answer' && focus === asked?.focus)
  const said = answer?.stamps[0]?.text
  if (said === undefined) return undefined
  return said.startsWith(DECLINED) ? said.slice(DECLINED.length) : said.split(' · ').at(-1)
}

/** A stamp's words as a card stamp shows them: the decision in large type, the rest under it. */
export const stampWords = (text: string): { readonly head: string; readonly rest: string } => {
  if (text.startsWith(DECLINED)) return { head: 'Declined', rest: text.slice(DECLINED.length) }
  const [head = '', ...rest] = text.split(' · ')
  return { head: capitalise(head), rest: rest.join(' · ') }
}
