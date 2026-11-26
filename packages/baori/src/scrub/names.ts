/** A cheap hint that a prompt may name a real person, so the hook can ask once. No name list, no network. */

const salutation =
  /(?:^|[\s(])(?:mr|mrs|ms|miss|dr|prof|dear|hi|hello|hey|mevr|mevrouw|meneer|dhr|mw|beste|hallo|herr|frau|lieber|liebe)\.?[ ]+\p{Lu}\p{Ll}+/iu
const pair = /\b(?=\p{Lu}\p{Ll}+[ ]+\p{Lu}\p{Ll}+\b)/gu

/** True when a capitalised pair starts inside a sentence, not at the start of the text or after a full stop. */
function pairInSentence(text: string): boolean {
  for (const hit of text.matchAll(pair)) {
    const before = text.slice(0, hit.index).trimEnd()
    if (before !== '' && !/[.!?:\n]$/.test(before) && !before.endsWith('\n')) return true
  }
  return false
}

/** True when the text looks like it holds a person's name: a greeting or title and a capitalised word, or two capitalised words in a row inside a sentence. */
export function mayHoldNames(text: string): boolean {
  return salutation.test(text) || pairInSentence(text)
}
