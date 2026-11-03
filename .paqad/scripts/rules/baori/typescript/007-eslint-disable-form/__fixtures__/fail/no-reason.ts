export function parse(raw: string): unknown {
  // eslint-disable-next-line @typescript-eslint/no-unsafe-return
  return JSON.parse(raw)
}

export function count(raw: string): number {
  // eslint-disable-next-line
  return raw.length
}
