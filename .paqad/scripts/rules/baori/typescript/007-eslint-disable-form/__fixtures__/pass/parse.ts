export function parse(raw: string): unknown {
  // eslint-disable-next-line @typescript-eslint/no-unsafe-return -- JSON.parse returns any by design
  return JSON.parse(raw)
}

export const note = 'eslint-disable is described in the rules'

/** Mentions eslint-disable in prose only. */
export const prose = true
