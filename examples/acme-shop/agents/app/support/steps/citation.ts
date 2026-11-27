/** A passage of the shop's own documents, as far as a reply cites it. */
export interface Passage {
  readonly address: string
  readonly source: { readonly name: string }
}

/** The line that tells the customer which of the shop's own passages the reply rests on. */
export function citation(policies: readonly Passage[] = []): string {
  const [cited] = policies
  return cited === undefined ? '' : ` See ${cited.address} (${cited.source.name}).`
}
