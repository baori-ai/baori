/**
 * The CI's OIDC identity token for Sigstore: GitHub Actions hands one out at ACTIONS_ID_TOKEN_REQUEST_URL to the
 * bearer of ACTIONS_ID_TOKEN_REQUEST_TOKEN, asked for audience sigstore (the job needs id-token: write); GitLab puts
 * one in SIGSTORE_ID_TOKEN when the job declares id_tokens with aud sigstore; CircleCI hands one out through
 * `circleci run oidc get --claims '{"aud":"sigstore"}'` (the V3 token in CIRCLE_OIDC_TOKEN_V3 is used only when it
 * already has that audience); Buildkite through `buildkite-agent oidc request-token --audience sigstore`. Nothing else is read from the CI
 * environment for the release: who signed comes from the verified certificate.
 */
import { execFile } from 'node:child_process'

import { releaseSignFailed } from '../release-errors.js'
import { tokenClaims } from '../keyless/fulcio.js'

/** The CI providers that sign keyless. */
export type CiProvider = 'github' | 'gitlab' | 'circleci' | 'buildkite'

/** A CI that can hand out a token: its provider and how to get the token. */
export interface CiTokenSource {
  readonly provider: CiProvider
  token(): Promise<string>
}

type Env = (name: string) => string | undefined

/** Runs a CI's own command and gives what it printed; a test stands in for the CLI. Never carries the output into an error. */
export type CiCommand = (command: string, args: readonly string[]) => Promise<string>

const runCommand: CiCommand = (command, args) =>
  new Promise((resolve, reject) => {
    execFile(
      command,
      [...args],
      { timeout: 10_000, maxBuffer: 64 * 1024, encoding: 'utf8' },
      (error, stdout) => {
        if (error === null) resolve(stdout.trim())
        else reject(new Error('the CI command failed'))
      },
    )
  })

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

const askedFor = async (
  command: CiCommand,
  [name, args]: readonly [string, readonly string[]],
): Promise<string | undefined> => {
  try {
    const token = await command(name, args)
    return token === '' ? undefined : token
  } catch {
    return undefined
  }
}

const circleciToken = async (env: Env, command: CiCommand): Promise<string> => {
  const asked = await askedFor(command, [
    'circleci',
    ['run', 'oidc', 'get', '--claims', JSON.stringify({ aud: audience })],
  ])
  const token = asked ?? env('CIRCLE_OIDC_TOKEN_V3')
  if (token === undefined || token === '')
    throw releaseSignFailed(
      'CircleCI gave no OIDC token; run circleci run oidc get --claims with aud sigstore, in a job that has an OIDC token',
    )
  return forSigstore(token)
}

const buildkiteToken = async (command: CiCommand): Promise<string> => {
  const token = await askedFor(command, [
    'buildkite-agent',
    ['oidc', 'request-token', '--audience', audience],
  ])
  if (token === undefined)
    throw releaseSignFailed(
      'Buildkite gave no OIDC token; run buildkite-agent oidc request-token --audience sigstore on an agent that allows it',
    )
  return forSigstore(token)
}

const present = (env: Env, name: string): boolean => (env(name) ?? '') !== ''

/** The CI this release runs in, when it hands out a token for Sigstore; undefined anywhere else. */
export function ciTokenSource(
  env: Env,
  fetcher: typeof fetch,
  command: CiCommand = runCommand,
): CiTokenSource | undefined {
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
  if (env('CIRCLECI') === 'true')
    return { provider: 'circleci', token: () => circleciToken(env, command) }
  if (env('BUILDKITE') === 'true')
    return { provider: 'buildkite', token: () => buildkiteToken(command) }
  return undefined
}
