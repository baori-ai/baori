export function read(raw: string): unknown {
  // eslint-disable-next-line @typescript-eslint/no-unsafe-return -- JSON.parse returns any
  return JSON.parse(raw)
}

export function size(raw: string): number {
  return raw.length // eslint-disable-line no-magic-numbers -- length is fine
}
