import { useId, type ReactElement } from 'react'

import type { CryptoApi } from '../../data/crypto/crypto-api.js'
import { useCrypto } from '../../hooks/crypto/use-crypto.js'
import { ConnectionTable } from './ConnectionTable.js'
import { JobTable } from './JobTable.js'

export interface CryptoPageProps {
  readonly api: CryptoApi
}

/** The Crypto page: what protects this server right now, read-only. */
export const CryptoPage = ({ api }: CryptoPageProps): ReactElement => {
  const title = useId()
  const crypto = useCrypto(api)
  return (
    <section className="crypto" aria-labelledby={title} data-crypto-status={crypto.status}>
      <h2 id={title}>Crypto</h2>
      {crypto.status === 'loading' ? <p role="status">Reading the crypto report.</p> : null}
      {crypto.status === 'failed' ? <p role="alert">{crypto.sentence}</p> : null}
      {crypto.status === 'ready' ? (
        <>
          <JobTable report={crypto.report} />
          <ConnectionTable report={crypto.report} />
        </>
      ) : null}
    </section>
  )
}
