/**
 * The cost estimate of one fix-it try (I24, AF-D98), shown before the try runs and always labelled an estimate.
 * Each try runs Paqad's short lane. When earlier tries recorded what they cost, the estimate is their middle value
 * with the lowest and highest as its range; otherwise it is worked out from the size of what the try reads and the
 * model's prices per million tokens, about four characters a token, with a range of half to double.
 */

/** What the estimate is made from: the try's context, the model's prices and the costs of earlier tries. */
export interface TryCostInput {
  /** The characters the try reads: the changed files and the run log it fixes. */
  readonly contextChars: number
  /** The model's price in US dollars per million input tokens and per million output tokens. */
  readonly pricePerMillion: { readonly input: number; readonly output: number }
  /** The US dollar cost of earlier tries of this project, newest last. */
  readonly pastTries?: readonly number[]
}

/** The estimate of one try, in US dollars. */
export interface TryCostEstimate {
  readonly label: 'estimate'
  readonly usd: number
  readonly low: number
  readonly high: number
  readonly basis: 'past_tries' | 'context_size'
  readonly sentence: string
}

type Figures = Omit<TryCostEstimate, 'label' | 'sentence'>

const charsPerToken = 4
/** The short lane reads its context about three times (plan, change, check) and writes about a fifth of it. */
const readPasses = 3
const writeShare = 0.2
const lastTries = 10

const dollars = (usd: number): string => `$${usd.toFixed(2)}`

/** The median of a sorted, non-empty list: the middle value, or the mean of the two middle values. */
const middle = (sorted: readonly number[]): number => {
  const half = Math.floor(sorted.length / 2)
  const pair = sorted.slice(half - 1 + (sorted.length % 2), half + 1)
  return pair.reduce((sum, one) => sum + one, 0) / pair.length
}

const isAmount = (amount: number): boolean => Number.isFinite(amount) && amount >= 0

function refuseBad(input: TryCostInput): void {
  const { contextChars, pricePerMillion } = input
  if (![contextChars, pricePerMillion.input, pricePerMillion.output].every(isAmount))
    throw new RangeError(
      'The try cost needs a context size and model prices of zero or more. Pass the prices of the model the try runs on.',
    )
}

function fromPast(past: readonly number[]): Figures {
  const sorted = [...past.slice(-lastTries)].sort((a, b) => a - b)
  return {
    usd: middle(sorted),
    low: Math.min(...sorted),
    high: Math.max(...sorted),
    basis: 'past_tries',
  }
}

function fromContext(input: TryCostInput): Figures {
  const tokens = (input.contextChars / charsPerToken) * readPasses
  const { input: inPrice, output: outPrice } = input.pricePerMillion
  const usd = (tokens * inPrice + tokens * writeShare * outPrice) / 1_000_000
  return { usd, low: usd / 2, high: usd * 2, basis: 'context_size' }
}

/** The estimate of one fix-it try, with the sentence a person reads before it runs. */
export function estimateTryCost(input: TryCostInput): TryCostEstimate {
  refuseBad(input)
  const past = (input.pastTries ?? []).filter(isAmount)
  const figures = past.length > 0 ? fromPast(past) : fromContext(input)
  const from =
    figures.basis === 'past_tries'
      ? `from the last ${String(Math.min(past.length, lastTries))} tries`
      : 'from the size of what it reads'
  const range = `between ${dollars(figures.low)} and ${dollars(figures.high)}`
  const sentence = `Estimate for this try: about ${dollars(figures.usd)} (${range}, ${from}). This is an estimate, not a bill.`
  return { label: 'estimate', ...figures, sentence }
}

/** Shows the estimate first, then runs the try: no try starts before its estimate is shown. */
export async function withTryEstimate<T>(
  input: TryCostInput,
  say: (line: string) => void,
  runTry: () => Promise<T>,
): Promise<T> {
  say(estimateTryCost(input).sentence)
  return runTry()
}
