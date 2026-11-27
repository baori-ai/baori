/** The part of a policy passage a reply names. */
export interface Passage {
  readonly address: string
  readonly source: { readonly name: string }
}

/** The closing line that names the passage a reply rests on, or nothing when none was found. */
export function citation(found: readonly Passage[] = []): string {
  const first = found[0]
  return first === undefined ? '' : ` See ${first.address} (${first.source.name}).`
}
