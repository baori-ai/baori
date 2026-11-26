export type RoadCode =
  | 'road-no-server'
  | 'road-no-server-id'
  | 'road-not-https'
  | 'road-redirect'
  | 'road-timeout'
  | 'road-policy-mismatch'
  | 'road-refused'
  | 'road-half-sent'
  | 'road-no-earlier-release'

/** A refusal on the runtime road. The message is the sentence a person reads. */
export class RoadError extends Error {
  readonly code: RoadCode
  readonly serverCode: string | undefined

  constructor(code: RoadCode, message: string, serverCode?: string) {
    super(message)
    this.name = 'RoadError'
    this.code = code
    this.serverCode = serverCode
  }
}

/** The plain sentence for each code, used when the road has nothing more specific to say. */
export const roadMessages: Readonly<Record<RoadCode, string>> = {
  'road-no-server':
    'This project is not connected to a server. Run baori policy:send --to <server address> first.',
  'road-no-server-id':
    'The connected server did not name itself, so a release cannot say which server it is for. Run baori policy:send --to <server address> again.',
  'road-not-https': 'The server address must start with https://. Only localhost may use http://.',
  'road-redirect':
    'The server answered with a redirect, and Baori does not follow it. Use the address the server gave you.',
  'road-timeout': 'The server did not answer in 30 seconds. Try again.',
  'road-policy-mismatch':
    'The server holds a different trust policy than this project. Run baori policy:send again.',
  'road-refused': 'The server refused the request.',
  'road-half-sent':
    'The source reached the server but the release did not. Run the release again to finish it.',
  'road-no-earlier-release': 'There is no earlier approved release to go back to.',
}

/** A RoadError for a code, with the standard sentence unless one is given. */
export function roadError(code: RoadCode, sentence?: string, serverCode?: string): RoadError {
  return new RoadError(code, sentence ?? roadMessages[code], serverCode)
}
