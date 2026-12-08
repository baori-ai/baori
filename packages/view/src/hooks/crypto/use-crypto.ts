import { useEffect, useState } from 'react'

import type { CryptoApi, CryptoReport } from '../../data/crypto/crypto-api.js'

/** What the Crypto page draws: loading, the report, or one sentence of why not. */
export type Crypto =
  | { readonly status: 'loading' }
  | { readonly status: 'ready'; readonly report: CryptoReport }
  | { readonly status: 'failed'; readonly sentence: string }

/** useCrypto reads the crypto report once; it changes nothing. */
export const useCrypto = (api: CryptoApi): Crypto => {
  const [state, setState] = useState<Crypto>({ status: 'loading' })
  useEffect(() => {
    let live = true
    api.report().then(
      (report) => {
        if (live) setState({ status: 'ready', report })
      },
      (error: unknown) => {
        if (live)
          setState({
            status: 'failed',
            sentence: error instanceof Error ? error.message : 'The guard did not answer.',
          })
      },
    )
    return () => {
      live = false
    }
  }, [api])
  return state
}
