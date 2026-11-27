/**
 * The CI's OIDC identity token for Sigstore: GitHub Actions hands one out at ACTIONS_ID_TOKEN_REQUEST_URL to the
 * bearer of ACTIONS_ID_TOKEN_REQUEST_TOKEN, asked for audience sigstore (the job needs id-token: write); GitLab puts
 * one in SIGSTORE_ID_TOKEN when the job declares id_tokens with aud sigstore. Nothing else is read from the CI
 * environment for the release: who signed comes from the verified certificate.
 */
import { releaseSignFailed } from '../release-errors.js'
import { tokenClaims } from '../keyless/fulcio.js'

/** The CI providers that sign keyless. */
export type CiProvider = 'github' | 'gitlab'

/** A CI that can hand out a token: its provider and how to get the token. */
export interface CiTokenSource {
  readonly provider: CiProvider
  token(): Promise<string>
}

type Env = (name: string) => string | undefined

const audience = 'sigstore'
const tokenTimeoutMs = 10_000

const forSigstore = (token: string): string => {
  const aud = tokenClaims(token).aud
  const audiences = Array.isArray(aud) ? aud : [aud]
  if (!audiences.includes(audience))
    throw releaseSignFailed(
      'the CI identity token is not for audience sigstore; ask the CI for aud sigstore',
    )
  return token
}

const githubToken = async (env: Env, fetcher: typeof fetch): Promise<string> => {
  const url = new URL(env('ACTIONS_ID_TOKEN_REQUEST_URL') ?? '')
  url.searchParams.set('audience', audience)
  let answer: { value?: unknown } | undefined
  try {
    const response = await fetcher(url.href, {
      headers: {
        authorization: `bearer ${env('ACTIONS_ID_TOKEN_REQUEST_TOKEN') ?? ''}`,
        accept: 'application/json',
      },
      signal: AbortSignal.timeout(tokenTimeoutMs),
    })
    answer = response.ok ? ((await response.json()) as { value?: unknown }) : undefined
  } catch {
    answer = undefined
  }
  if (typeof answer?.value !== 'string')
    throw releaseSignFailed(
      'GitHub Actions gave no OIDC token; give the job permissions id-token: write',
    )
  return forSigstore(answer.value)
}

const present = (env: Env, name: string): boolean => (env(name) ?? '') !== ''

/** The CI this release runs in, when it hands out a token for Sigstore; undefined anywhere else. */
export function ciTokenSource(env: Env, fetcher: typeof fetch): CiTokenSource | undefined {
  if (
    env('GITHUB_ACTIONS') === 'true' &&
    present(env, 'ACTIONS_ID_TOKEN_REQUEST_URL') &&
    present(env, 'ACTIONS_ID_TOKEN_REQUEST_TOKEN')
  )
    return { provider: 'github', token: () => githubToken(env, fetcher) }
  if (env('GITLAB_CI') === 'true' && present(env, 'SIGSTORE_ID_TOKEN'))
    return {
      provider: 'gitlab',
      token: () => Promise.resolve(forSigstore(env('SIGSTORE_ID_TOKEN') ?? '')),
    }
  return undefined
}
