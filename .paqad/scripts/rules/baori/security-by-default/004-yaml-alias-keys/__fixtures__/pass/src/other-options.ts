const listing = { uniqueKeys: false, maxAliasCount: -1 }

export function describe(): string {
  return JSON.stringify(listing)
}
