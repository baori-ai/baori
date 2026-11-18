import { BuildError } from '../BuildError.js'

/** The catalog entries of config/signin.ts. */
export const signInCodes = ['signin-outside-file', 'signin-bad-entry'] as const

export function signInOutsideFile(file: string): BuildError {
  return new BuildError(
    'signin-outside-file',
    `${file} calls defineSignIn. Name the issuers in config/signin.ts only.`,
  )
}

export function signInBadEntry(why: string): BuildError {
  return new BuildError(
    'signin-bad-entry',
    `config/signin.ts ${why}. Read every address, audience and client value with env(), list each issuer's kinds and entry groups, and build again.`,
  )
}
