/** The part of a handbook passage an answer names. */
export interface Passage {
  readonly address: string
}

/** The title of the document a passage came from: the first part of its address. */
export function documentOf(found: readonly Passage[] = []): string {
  return found[0]?.address.split(' > ')[0] ?? ''
}
