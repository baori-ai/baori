/** A refusal of the state file or the receipt: a stable code and the next step in plain words. */
export class PhaseIFileError extends Error {
  override readonly name = 'PhaseIFileError'
  readonly code: string
  readonly nextStep: string

  constructor(code: string, what: string, nextStep: string) {
    super(`${what} ${nextStep}`)
    this.code = code
    this.nextStep = nextStep
  }
}
