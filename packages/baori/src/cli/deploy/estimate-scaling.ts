import { badFlag } from '../../errors/cli.js'

/** The size an estimate is asked for; the Go command prices one lane, none reserved and 1024 MB unless named. */
export interface EstimateScaling {
  readonly lanes?: number
  readonly reserved?: number
  readonly memoryMb?: number
}

const scaling = [
  { name: 'lanes', flag: 'lanes', least: 1 },
  { name: 'reserved', flag: 'reserved', least: 0 },
  { name: 'memoryMb', flag: 'memory-mb', least: 1 },
] as const

const usage =
  'baori deploy --target <target> --estimate [--lanes <n>] [--reserved <n>] [--memory-mb <n>]'

/** The scaling flags as parseArgs takes them. */
export const scalingOptions = {
  lanes: { type: 'string' },
  reserved: { type: 'string' },
  'memory-mb': { type: 'string' },
} as const

/** Reads the scaling flags. Text that is no number stays NaN, which the check refuses by the flag's name. */
export function scalingOf(values: Readonly<Record<string, unknown>>): EstimateScaling {
  return Object.fromEntries(
    scaling.flatMap(({ name, flag }) => {
      const value = values[flag]
      return typeof value === 'string'
        ? [[name, value.trim() === '' ? Number.NaN : Number(value)]]
        : []
    }),
  )
}

/** Refuses a scaling that is no whole number or that comes without --estimate: only an estimate reads it. */
export function checkScaling(asked: EstimateScaling, estimate: boolean): void {
  for (const { name, flag, least } of scaling) {
    const value = asked[name]
    if (value === undefined) continue
    if (!estimate) throw badFlag(`--${flag} sizes an estimate, so it needs --estimate`, usage)
    if (!Number.isSafeInteger(value) || value < least)
      throw badFlag(`--${flag} takes a whole number from ${String(least)} up`, usage)
  }
}

/** The Go command's own flags for the scaling asked for. */
export const scalingArgs = (asked: EstimateScaling): string[] =>
  scaling.flatMap(({ name, flag }) => {
    const value = asked[name]
    return value === undefined ? [] : [`--${flag}`, String(value)]
  })
