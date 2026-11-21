/** What baori ship hands to Egret: the reduced projection and the signed image, never a secret. */
export interface Release {
  readonly contract_version: '1'
  readonly environment: string
  readonly registry: string
  readonly image_digest: string
  readonly image_payload: string
  readonly image_signature: string
  readonly idempotency_key: string
  readonly projection: { readonly agents: readonly ProjectedAgent[] }
}

interface ProjectedAgent {
  readonly name: string
  readonly module: string | null
  readonly steps: number
}

/** One hand-over: Egret's address, the scoped key sent only as a header, and the release. */
export interface HandOverRequest {
  readonly url: string
  readonly key: string
  readonly release: Release
}

/** How a release reaches Egret. The real one posts it; a test gives its own. */
export type HandOver = (request: HandOverRequest) => Promise<void>

/** Posts the release to Egret with the key as a bearer header and the digest as the idempotency key. */
export const egretHandOver: HandOver = async ({ url, key, release }) => {
  const answer = await fetch(new URL('/api/releases', url), {
    method: 'POST',
    headers: {
      authorization: `Bearer ${key}`,
      'content-type': 'application/json',
      'idempotency-key': release.idempotency_key,
    },
    body: JSON.stringify(release),
  })
  if (!answer.ok) throw new Error(`Egret answered ${String(answer.status)}`)
}
