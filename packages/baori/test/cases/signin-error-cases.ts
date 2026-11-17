import type { CatalogCode } from '../../src/index.js'
import { compileSignIn, defineSignIn, takeSignIn } from '../../src/signin/define-signin.js'

/** The catalog cases of config/signin.ts. */
export const signInCases: readonly (readonly [CatalogCode, string, () => Promise<unknown>])[] = [
  [
    'signin-outside-file',
    'defineSignIn in a file other than config/signin.ts',
    async (): Promise<unknown> => {
      await Promise.resolve()
      defineSignIn({ issuers: {} })
      return takeSignIn('config/connections.ts')
    },
  ],
  [
    'signin-bad-entry',
    'an issuer whose key set address is written as a value',
    async (): Promise<unknown> => {
      await Promise.resolve()
      return compileSignIn({ issuers: { shop: { issuer: 'https://x', jwks: 'https://x/keys' } } })
    },
  ],
]
