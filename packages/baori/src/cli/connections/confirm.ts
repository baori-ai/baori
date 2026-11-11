import { createInterface } from 'node:readline/promises'

/** One yes or no question, answered by the person at the terminal. */
export type Confirm = (question: string) => Promise<boolean>

/** A stream that may be a terminal. */
type Stream<S> = S & { readonly isTTY?: boolean }

/**
 * The question a person answers at the terminal, or nothing when the command has no terminal on
 * both sides. Only yes, or y, is a yes.
 */
export function terminalConfirm(
  input: Stream<NodeJS.ReadableStream> = process.stdin,
  output: Stream<NodeJS.WritableStream> = process.stdout,
): Confirm | undefined {
  if (input.isTTY !== true || output.isTTY !== true) return undefined
  return async (question) => {
    const asking = createInterface({ input, output })
    try {
      const answer = await asking.question(`${question} Type yes to send it: `)
      return /^y(es)?$/iu.test(answer.trim())
    } finally {
      asking.close()
    }
  }
}
