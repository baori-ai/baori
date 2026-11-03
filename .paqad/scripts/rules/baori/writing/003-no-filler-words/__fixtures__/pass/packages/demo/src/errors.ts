// Errors for the demo; this comment can say it is easy, comments are not messages.
export class RetryError extends Error {
  constructor(step: string) {
    super(`Step ${step} failed three times. Check the service and run it again.`)
  }
}
